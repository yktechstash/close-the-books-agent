package office

import (
	"fmt"
	"strings"

	"github.com/yktechstash/close-the-books-agent/internal/agent"
)

// letter writes the email about what is new for people. It returns no subject if
// nothing needs them.
func letter(n agent.News, currency, site string) (subject, text string) {
	if len(n.Asked) == 0 {
		return "", ""
	}
	subject = n.Client + ": 1 new question"
	if len(n.Asked) > 1 {
		subject = fmt.Sprintf("%s: %d new questions", n.Client, len(n.Asked))
	}
	var b strings.Builder
	for i, q := range n.Asked {
		fmt.Fprintf(&b, "%d. %s\n", i+1, q.Title)
		if q.Effect != 0 {
			fmt.Fprintf(&b, "   Effect on the books: %s %s\n", q.Effect, currency)
		}
		fmt.Fprintf(&b, "   %s\n\n", q.Next)
	}
	fmt.Fprintf(&b, "Questions waiting for an answer: %d. Nothing changes until a person approves it.\n", n.Waiting)
	if site != "" {
		fmt.Fprintf(&b, "%s\n", site)
	}
	return subject, b.String()
}
