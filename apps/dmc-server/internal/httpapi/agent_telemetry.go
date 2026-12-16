package httpapi

import (
	"context"
	"strings"
	"time"

	"github.com/superard/anducore-dmc/apps/dmc-server/internal/auth"
	"github.com/superard/anducore-dmc/apps/dmc-server/internal/store/sqlcgen"
	agentv1 "github.com/superard/anducore-dmc/packages/protocol/gen/go/dmc/agent/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	deviceMetricsRetention        = 24 * time.Hour
	deviceInventoryMinInterval    = 5 * time.Minute
	deviceMetricsMinInterval      = 30 * time.Second
	deviceUserSessionsMinInterval = 30 * time.Second
	deviceMetricsMaxPerDevice     = 2880
)

func telemetryStatusAccepted(status string) bool {
	return status == "online" || status == "offline"
}

func (s *Server) storeAgentInventory(ctx context.Context, deviceID string, report *agentv1.InventoryReport) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil || !telemetryStatusAccepted(device.Status) {
		return
	}
	now := time.Now()
	current, inventoryErr := s.queries.GetDeviceInventory(ctx, deviceID)
	hasInventory := inventoryErr == nil
	if hasInventory && now.UnixMilli()-current.UpdatedAt < deviceInventoryMinInterval.Milliseconds() {
		return
	}
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(report)
	if err != nil {
		s.logger.Warn("serializar inventário do agente", "device_id", deviceID, "error", err)
		return
	}
	nowMs := now.UnixMilli()
	if err := s.queries.UpsertDeviceInventory(ctx, storegen.UpsertDeviceInventoryParams{
		DeviceID: deviceID, ReportJson: string(encoded), CreatedAt: nowMs, UpdatedAt: nowMs,
	}); err != nil {
		s.logger.Warn("persistir inventário do agente", "device_id", deviceID, "error", err)
		return
	}
	if !hasInventory {
		s.audit(context.Background(), nullString(""), "device.inventory_received", "device", deviceID, map[string]any{
			"architecture": report.Architecture, "cpu_model": report.CpuModel, "cpu_logical_cores": report.CpuLogicalCores,
			"memory_total_bytes": report.MemoryTotalBytes, "disk_count": len(report.Disks), "network_interface_count": len(report.NetworkInterfaces),
			"hardware_component_count": len(report.GetHardware().GetComponents()), "hardware_collection_state": report.GetHardware().GetCollectionState(),
		}, "")
	}
}

func (s *Server) storeAgentUserSessions(ctx context.Context, deviceID string, report *agentv1.UserSessionsReport) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil || !telemetryStatusAccepted(device.Status) {
		return
	}
	now := time.Now()
	current, sessionsErr := s.queries.GetDeviceUserSessions(ctx, deviceID)
	hasSessions := sessionsErr == nil
	if hasSessions && now.UnixMilli()-current.UpdatedAt < deviceUserSessionsMinInterval.Milliseconds() {
		return
	}
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(report)
	if err != nil {
		s.logger.Warn("serializar sessões de usuário do agente", "device_id", deviceID, "error", err)
		return
	}
	nowMs := now.UnixMilli()
	if err := s.queries.UpsertDeviceUserSessions(ctx, storegen.UpsertDeviceUserSessionsParams{
		DeviceID: deviceID, ReportJson: string(encoded), CreatedAt: nowMs, UpdatedAt: nowMs,
	}); err != nil {
		s.logger.Warn("persistir sessões de usuário do agente", "device_id", deviceID, "error", err)
		return
	}
	if lastUser := strings.TrimSpace(report.LastLoggedInUser); lastUser != "" {
		if err := s.queries.UpdateDeviceLastLoggedInUser(ctx, storegen.UpdateDeviceLastLoggedInUserParams{
			ID: deviceID, LastLoggedInUser: nullString(lastUser),
		}); err != nil {
			s.logger.Warn("atualizar último usuário do dispositivo", "device_id", deviceID, "error", err)
		}
	}
	if !hasSessions {
		s.audit(context.Background(), nullString(""), "device.user_sessions_received", "device", deviceID, map[string]any{
			"collection_state": report.CollectionState, "session_count": len(report.Sessions), "last_logged_in_user": report.LastLoggedInUser,
		}, "")
	}
}

func (s *Server) storeAgentMetrics(ctx context.Context, deviceID string, report *agentv1.MetricsReport) {
	device, err := s.queries.GetDeviceByID(ctx, deviceID)
	if err != nil || !telemetryStatusAccepted(device.Status) {
		return
	}
	now := time.Now()
	latest, err := s.queries.ListDeviceMetricsSamples(ctx, storegen.ListDeviceMetricsSamplesParams{DeviceID: deviceID, LimitCount: 1})
	if err == nil && len(latest) > 0 && now.UnixMilli()-latest[0].CreatedAt < deviceMetricsMinInterval.Milliseconds() {
		return
	}
	encoded, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(report)
	if err != nil {
		s.logger.Warn("serializar métricas do agente", "device_id", deviceID, "error", err)
		return
	}
	id, err := auth.NewID("met")
	if err != nil {
		s.logger.Warn("gerar id de métricas", "device_id", deviceID, "error", err)
		return
	}
	if err := s.queries.InsertDeviceMetricsSample(ctx, storegen.InsertDeviceMetricsSampleParams{
		ID: id, DeviceID: deviceID, ReportJson: string(encoded), CreatedAt: now.UnixMilli(),
	}); err != nil {
		s.logger.Warn("persistir métricas do agente", "device_id", deviceID, "error", err)
		return
	}
	if err := s.queries.DeleteExcessDeviceMetricsSamples(ctx, storegen.DeleteExcessDeviceMetricsSamplesParams{
		DeviceID: deviceID, KeepCount: deviceMetricsMaxPerDevice,
	}); err != nil {
		s.logger.Warn("limpar excesso de métricas do dispositivo", "device_id", deviceID, "error", err)
	}
	if err := s.queries.DeleteOldDeviceMetricsSamples(ctx, now.Add(-deviceMetricsRetention).UnixMilli()); err != nil {
		s.logger.Warn("limpar métricas antigas", "error", err)
	}
}
