package task

// Task type name constants.
// Follow the naming convention: "group:action"
const (
	TypeEmailSend = "email:send"
	TypeCleanup   = "system:cleanup"
)

type EmailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}
