# 0001: Ein Go-Programm mit eingebetteter Oberfläche

**Kontext.** Homelabs brauchen einfache Installation und wenig RAM.

**Alternativen.** Getrennte Dienste für API und Oberfläche; Node als Backend.

**Entscheidung.** Ein modularer Monolith in Go. Die Module liegen nach Fachbereichen unter `internal/`, die Oberfläche ist als
statischer Build eingebettet. Hintergrundarbeit läuft im selben Prozess.

**Folgen.** Ein Container, ein Volume, ein Backup. Mehrere Instanzen auf demselben Datenordner sind nicht möglich; eine Sperrdatei verhindert es.
