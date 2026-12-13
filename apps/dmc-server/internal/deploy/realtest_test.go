package deploy

import (
	"context"
	"os"
	"testing"
)

// TestRealSMBDeployment valida o fluxo SMB/RPC real contra um destino de
// laboratório. Só executa com DMC_TEST_SMB_HOST/USER/PASS definidos.
func TestRealSMBDeployment(t *testing.T) {
	host := os.Getenv("DMC_TEST_SMB_HOST")
	user := os.Getenv("DMC_TEST_SMB_USER")
	pass := os.Getenv("DMC_TEST_SMB_PASS")
	msi := os.Getenv("DMC_TEST_SMB_MSI")
	if host == "" || user == "" || pass == "" || msi == "" {
		t.Skip("variáveis de teste real não definidas")
	}
	target := Target{
		Host:       host,
		OSType:     "windows",
		Username:   user,
		Password:   pass,
		AuthMethod: "ntlm",
		Protocol:   "smb_rpc",
	}
	opts := Options{
		ServerURL:         "http://192.168.68.1:8080",
		EnrollmentCode:    "TESTE-VALIDACAO-MANUAL",
		AllowInsecureHTTP: true,
		Artifacts: Artifacts{
			WindowsMSIPath: msi,
		},
	}
	ctx := context.Background()
	err := InstallTarget(ctx, target, opts, func(stage string) {
		t.Logf("stage=%s", stage)
	})
	if err != nil {
		t.Fatalf("falha: %v", err)
	}
	t.Log("SUCESSO TOTAL")
}
