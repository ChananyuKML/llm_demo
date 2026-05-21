package entity

type User struct {
	ID     uint
	Email  string
	Salary float64
	Roles  []string
}

func (u *User) IsAdmin() bool {
	for _, r := range u.Roles {
		if r == "admin" {
			return true
		}
	}
	return false
}

// Represents a single message in the LLM chat history
type ChatMessage struct {
	Role    string // "user" or "assistant"
	Content string
}
