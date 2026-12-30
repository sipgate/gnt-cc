package logging

import (
	"fmt"
	"os"
	"sort"
	"strings"

	log "github.com/sirupsen/logrus"
)

// gntFormatter renders logrus entries in the shape of gin's request log
// lines, so the two interleave readably in one output stream:
//
//	[GNT-CC] 2026/12/30 - 13:05:12 | DEBUG | 200 | 60.67ms | HQ | GET /2/jobs
//	[GIN]   2026/12/30 - 13:05:08 | 200 | 259.29ms | GET "/api/v1/..."
type gntFormatter struct{}

func (f gntFormatter) Format(entry *log.Entry) ([]byte, error) {
	var b strings.Builder

	b.WriteString("[GNT-CC] ")
	b.WriteString(entry.Time.Format("2006/01/02 - 15:04:05"))
	b.WriteString(" | ")
	b.WriteString(strings.ToUpper(entry.Level.String()))
	b.WriteString(" | ")

	// RAPI request entries use the same column order as the [GIN]
	// access log (status | duration | request | client | method
	// target), where "client" is the remote cluster. request is "-"
	// for poller-originated calls that belong to no request.
	if entry.Message == "RAPI request" {
		data := entry.Data
		id := data["request"]
		if id == nil {
			id = "-"
		}
		fmt.Fprintf(&b, "%v | %v | request=%v | %v | %v %v",
			data["status"], data["duration"], id, data["cluster"], data["method"], data["slug"])
		b.WriteByte('\n')
		return []byte(b.String()), nil
	}

	b.WriteString(entry.Message)

	keys := make([]string, 0, len(entry.Data))
	for key := range entry.Data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(&b, " %s=%s", key, quoteIfNeeded(entry.Data[key]))
	}

	b.WriteByte('\n')
	return []byte(b.String()), nil
}

func quoteIfNeeded(value interface{}) string {
	text := fmt.Sprintf("%v", value)
	if strings.ContainsAny(text, " \t=") {
		return fmt.Sprintf("%q", text)
	}
	return text
}

// Init installs the gin-like formatter. Call once at startup, after
// config parsing has set the level. Output goes to stdout, same as
// gin's request log, so both streams interleave in order.
func Init() {
	log.SetFormatter(gntFormatter{})
	log.SetOutput(os.Stdout)
}
