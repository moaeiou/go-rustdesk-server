package protocol

const (
	MaxPeerIDLength    = 253
	MaxRelayUUIDLength = 128
)

func ValidPeerID(id string) bool {
	return len(id) > 0 && len(id) <= MaxPeerIDLength
}

func ValidRelayUUID(value string) bool {
	if len(value) == 0 || len(value) > MaxRelayUUIDLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		char := value[i]
		if !(char >= 'a' && char <= 'z') &&
			!(char >= 'A' && char <= 'Z') &&
			!(char >= '0' && char <= '9') &&
			char != '-' && char != '_' {
			return false
		}
	}
	return true
}
