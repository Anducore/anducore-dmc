package licensing

import "time"

const (
	// RenewalInterval é a periodicidade alvo de renovação online.
	RenewalInterval = 24 * time.Hour
	// OfflineGracePeriod é a tolerância máxima após a última validação online.
	OfflineGracePeriod = 30 * 24 * time.Hour
)

type OperationalStatus string

const (
	StatusUnactivated OperationalStatus = "unactivated"
	StatusValid       OperationalStatus = "valid"
	StatusGrace       OperationalStatus = "grace"
	StatusExpired     OperationalStatus = "expired"
	StatusRevoked     OperationalStatus = "revoked"
)

type OperationalState struct {
	Status          OperationalStatus `json:"status"`
	RenewalDue      bool              `json:"renewal_due"`
	GraceEndsAt     int64             `json:"grace_ends_at,omitempty"`
	SecondsUntilEnd int64             `json:"seconds_until_end,omitempty"`
}

// EvaluateOperationalState calcula o estado local da licença. A validade técnica
// controla operação normal; depois dela, o último estado validado pode ser usado
// somente até o fim da tolerância de 30 dias contada da última validação online.
func EvaluateOperationalState(expiresAtUnix, lastValidatedAtUnix int64, now time.Time) OperationalState {
	if expiresAtUnix <= 0 || lastValidatedAtUnix <= 0 {
		return OperationalState{Status: StatusUnactivated}
	}
	graceEndsAt := time.Unix(lastValidatedAtUnix, 0).Add(OfflineGracePeriod).Unix()
	state := OperationalState{
		RenewalDue:  !now.Before(time.Unix(lastValidatedAtUnix, 0).Add(RenewalInterval)),
		GraceEndsAt: graceEndsAt,
	}
	if now.Unix() < expiresAtUnix {
		state.Status = StatusValid
		state.SecondsUntilEnd = expiresAtUnix - now.Unix()
		return state
	}
	if now.Unix() < graceEndsAt {
		state.Status = StatusGrace
		state.SecondsUntilEnd = graceEndsAt - now.Unix()
		return state
	}
	state.Status = StatusExpired
	return state
}

// CanUseCapacity indica se o estado operacional ainda permite aprovar novos
// dispositivos dentro da capacidade já validada.
func CanUseCapacity(status OperationalStatus) bool {
	return status == StatusValid || status == StatusGrace
}
