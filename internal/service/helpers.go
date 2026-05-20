package service

func isKnownRole(role string) bool {
	return role == "admin" || role == "user"
}
