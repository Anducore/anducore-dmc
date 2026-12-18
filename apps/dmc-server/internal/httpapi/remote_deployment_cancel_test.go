package httpapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/deploy"
)

func seedRemoteDeployment(t *testing.T, db *sql.DB, deploymentID string, status string, targetIDs []string) {
	t.Helper()
	now := time.Now().UnixMilli()
	_, err := db.Exec(`INSERT INTO remote_deployments (
		id, label, server_url, allow_insecure_http, status, total_targets, succeeded_targets, failed_targets,
		enrollment_code_id, created_by, created_at, started_at, finished_at
	) VALUES (?, NULL, 'http://127.0.0.1:8080', 1, ?, ?, 0, 0, NULL, NULL, ?, NULL, NULL)`, deploymentID, status, len(targetIDs), now)
	if err != nil {
		t.Fatalf("semear implantação: %v", err)
	}
	for _, targetID := range targetIDs {
		_, err := db.Exec(`INSERT INTO remote_deployment_targets (
			id, deployment_id, host, os_type, port, username, auth_method, status, stage, detail, created_at, started_at, finished_at, protocol
		) VALUES (?, ?, '127.0.0.1', 'windows', 1, 'administrator', 'ntlm', 'pending', '', NULL, ?, NULL, NULL, 'winrm')`, targetID, deploymentID, now)
		if err != nil {
			t.Fatalf("semear alvo de implantação: %v", err)
		}
	}
}

func remoteDeploymentStatus(t *testing.T, db *sql.DB, deploymentID string) string {
	t.Helper()
	var status string
	if err := db.QueryRow(`SELECT status FROM remote_deployments WHERE id = ?`, deploymentID).Scan(&status); err != nil {
		t.Fatalf("consultar status da implantação: %v", err)
	}
	return status
}

func remoteTargetStatuses(t *testing.T, db *sql.DB, deploymentID string) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT id, status FROM remote_deployment_targets WHERE deployment_id = ?`, deploymentID)
	if err != nil {
		t.Fatalf("consultar alvos: %v", err)
	}
	defer rows.Close()
	statuses := map[string]string{}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			t.Fatalf("ler alvo: %v", err)
		}
		statuses[id] = status
	}
	return statuses
}

func TestCancelRemoteDeploymentConvergesToCanceled(t *testing.T) {
	server, db := newTestServer(t)
	deploymentID := "dep_cancel_test"
	targetIDs := make([]string, 0, 40)
	targets := make([]remoteDeploymentTargetRequest, 0, 40)
	for index := 0; index < 40; index++ {
		targetIDs = append(targetIDs, fmt.Sprintf("det_%d", index))
		// Porta 1 em localhost recusa conexão rapidamente; qualquer corrida
		// entre recusa e cancelamento converge para "canceled" pelo contexto.
		target := validTarget()
		target.Host = "127.0.0.1"
		target.Port = 1
		targets = append(targets, target)
	}
	seedRemoteDeployment(t, db, deploymentID, "running", targetIDs)

	// Cancela antes mesmo do início: todos os alvos devem convergir para
	// "canceled" sem depender de tempo de rede.
	batchCtx, cancelBatch := context.WithCancel(context.Background())
	server.deploymentCancels.Store(deploymentID, cancelBatch)
	cancelBatch()
	go server.runRemoteDeployment(batchCtx, deploymentID, targets, targetIDs, 0, 0, deploy.Options{
		ServerURL:      "http://127.0.0.1:8080",
		EnrollmentCode: "TESTE-CODIGO",
	})

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if remoteDeploymentStatus(t, db, deploymentID) == "canceled" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if status := remoteDeploymentStatus(t, db, deploymentID); status != "canceled" {
		t.Fatalf("status final da implantação = %s, esperava canceled", status)
	}
	for targetID, status := range remoteTargetStatuses(t, db, deploymentID) {
		if status != "canceled" {
			t.Fatalf("alvo %s com status %s, esperava canceled", targetID, status)
		}
	}
}

func TestCancelRemoteDeploymentEndpointResponses(t *testing.T) {
	handler, db := newTestHandler(t)
	adminCookie := createVerifiedAdminSession(t, handler)

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_inexistente/cancel", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("implantação inexistente: código %d, esperava 404", response.Code)
	}

	seedRemoteDeployment(t, db, "dep_finished", "succeeded", []string{"det_f1"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_finished/cancel", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("implantação concluída: código %d, esperava 409", response.Code)
	}

	seedRemoteDeployment(t, db, "dep_orphan", "running", []string{"det_o1"})
	response = performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_orphan/cancel", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusConflict {
		t.Fatalf("implantação sem execução neste processo: código %d, esperava 409", response.Code)
	}
}

func TestCancelRemoteDeploymentEndpointInvokesCancel(t *testing.T) {
	server, db := newTestServer(t)
	handler := server.Handler()
	adminCookie := createVerifiedAdminSession(t, handler)

	seedRemoteDeployment(t, db, "dep_live", "running", []string{"det_l1"})
	cancelled := make(chan struct{})
	server.deploymentCancels.Store("dep_live", context.CancelFunc(func() { close(cancelled) }))
	defer server.deploymentCancels.Delete("dep_live")

	response := performJSONRequest(t, handler, http.MethodPost, "/api/v1/remote-deployments/dep_live/cancel", []byte(`{}`), adminCookie, true)
	if response.Code != http.StatusAccepted {
		t.Fatalf("cancelamento de implantação em andamento: código %d, esperava 202", response.Code)
	}
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("função de cancelamento não invocada pelo endpoint")
	}
	for targetID, status := range remoteTargetStatuses(t, db, "dep_live") {
		if status != "canceled" {
			t.Fatalf("alvo %s com status %s após cancelamento, esperava canceled otimista", targetID, status)
		}
	}
}
