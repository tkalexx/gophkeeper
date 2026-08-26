package version

var (
	// Version — семантическая или git-версия сборки.
	Version = "dev"
	// BuildDate — время сборки в UTC (RFC3339).
	BuildDate = "unknown"
	// Commit — короткий хеш git-коммита.
	Commit = "unknown"
)

// Info возвращает человекочитаемую строку с версией и датой сборки.
func Info() string {
	return "gophkeeper " + Version + " (commit " + Commit + ", built " + BuildDate + ")"
}
