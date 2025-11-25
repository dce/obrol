package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"git.sr.ht/~dce/obrol/internal"
	"github.com/pelletier/go-toml/v2"
	yaml "gopkg.in/yaml.v3"
)

type Config struct {
	BaseDir string `toml:"basedir"`
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "obrol", "config.toml")
}

func expandHome(p string) string {
	if p == "~" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			return h
		}
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

func main() {
	defCfg := defaultConfigPath()
	cfgFlag := flag.String("c", defCfg, "path to config file")
	flag.Parse()

	cfgPath := *cfgFlag
	if cfgPath == "" {
		fmt.Fprintln(os.Stderr, "no config path provided and could not determine default")
		os.Exit(1)
	}
	cfgPath = expandHome(cfgPath)
	cfgPath = filepath.Clean(cfgPath)

	if fi, err := os.Stat(cfgPath); err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "config not found: %s\n", cfgPath)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "error accessing config %s: %v\n", cfgPath, err)
		os.Exit(1)
	} else if fi.IsDir() {
		fmt.Fprintf(os.Stderr, "config path is a directory, expected file: %s\n", cfgPath)
		os.Exit(1)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to read config %s: %v\n", cfgPath, err)
		os.Exit(1)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "failed to parse TOML in %s: %v\n", cfgPath, err)
		os.Exit(1)
	}

	if strings.TrimSpace(cfg.BaseDir) == "" {
		fmt.Fprintln(os.Stderr, "config missing required 'basedir' property")
		os.Exit(1)
	}

	base := filepath.Clean(expandHome(cfg.BaseDir))
	if fi, err := os.Stat(base); err != nil {
		if os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "basedir does not exist: %s\n", base)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "error accessing basedir %s: %v\n", base, err)
		os.Exit(1)
	} else if !fi.IsDir() {
		fmt.Fprintf(os.Stderr, "basedir is not a directory: %s\n", base)
		os.Exit(1)
	}

	// Subcommands
	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		if err := cmdList(base); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "add":
		if err := cmdAdd(base, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "update":
		if err := cmdUpdate(base, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "note":
		if err := cmdNote(base, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "touch":
		if err := cmdTouch(base, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", args[0])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: obrol [-c config] <subcommand>\n")
	fmt.Fprintf(os.Stderr, "Subcommands:\n")
	fmt.Fprintf(os.Stderr, "  list                     List contacts from basedir\n")
	fmt.Fprintf(os.Stderr, "  add [flags] Name         Add a new contact file\n")
	fmt.Fprintf(os.Stderr, "    --email string         Email address\n")
	fmt.Fprintf(os.Stderr, "    --phone string         Phone number\n")
	fmt.Fprintf(os.Stderr, "    --location string      Location\n")
	fmt.Fprintf(os.Stderr, "    --last-contact string  Last contact date (YYYY-MM-DD)\n")
	fmt.Fprintf(os.Stderr, "  update [flags] Name      Update a contact by name (case-insensitive substring)\n")
	fmt.Fprintf(os.Stderr, "    --email string         New email\n")
	fmt.Fprintf(os.Stderr, "    --phone string         New phone\n")
	fmt.Fprintf(os.Stderr, "    --location string      New location\n")
	fmt.Fprintf(os.Stderr, "    --last-contact string  New last contact (YYYY-MM-DD)\n")
	fmt.Fprintf(os.Stderr, "  note [flags] Name        Append or prepend a dated note\n")
	fmt.Fprintf(os.Stderr, "    -m, --message string   Note line (repeat for multi-line)\n")
	fmt.Fprintf(os.Stderr, "    -f, --file path        Read note from file\n")
	fmt.Fprintf(os.Stderr, "        --stdin            Read note from stdin\n")
	fmt.Fprintf(os.Stderr, "    -e, --edit             Open $EDITOR to compose note\n")
	fmt.Fprintf(os.Stderr, "        --date YYYY-MM-DD  Override date (default: today)\n")
	fmt.Fprintf(os.Stderr, "        --prepend          Prepend note instead of append\n")
	fmt.Fprintf(os.Stderr, "        --touch            Also update last contact to today\n")
	fmt.Fprintf(os.Stderr, "  touch Name               Set last contact to today\n")
}

func isMarkdown(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
}

func cmdList(base string) error {
	var paths []string
	err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// Skip entries we cannot access
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if isMarkdown(d.Name()) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed scanning basedir: %w", err)
	}

	var contacts []*internal.Contact
	for _, p := range paths {
		c, err := internal.LoadContactFromFile(p)
		if err != nil {
			// Warn and continue
			fmt.Fprintf(os.Stderr, "skip %s: %v\n", p, err)
			continue
		}
		contacts = append(contacts, c)
	}

	sort.Slice(contacts, func(i, j int) bool { return contacts[i].Name < contacts[j].Name })

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "Name\tLast Contact\tEmail\tPhone\tLocation")
	for _, c := range contacts {
		last := ""
		if !c.LastContact.IsZero() {
			last = c.LastContact.Format("2006-01-02")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", c.Name, last, c.Email, c.Phone, c.Location)
	}
	return tw.Flush()
}

func sanitizeName(parts []string) string {
	name := strings.Join(parts, " ")
	name = strings.TrimSpace(name)
	name = strings.Join(strings.Fields(name), " ")
	name = strings.ReplaceAll(name, "/", "-")
	name = strings.ReplaceAll(name, "\\", "-")
	return name
}

func cmdAdd(base string, args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	email := fs.String("email", "", "Email")
	phone := fs.String("phone", "", "Phone number")
	location := fs.String("location", "", "Location")
	last := fs.String("last-contact", "", "Last contact (YYYY-MM-DD)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("add requires a name: obrol add [flags] Firstname Lastname")
	}
	name := sanitizeName(rest)
	if name == "" {
		return fmt.Errorf("empty name after sanitization")
	}

	if strings.TrimSpace(*last) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*last)); err != nil {
			return fmt.Errorf("invalid --last-contact, want YYYY-MM-DD: %v", err)
		}
	}

	filename := name + ".md"
	outPath := filepath.Join(base, filename)
	if _, err := os.Stat(outPath); err == nil {
		return fmt.Errorf("contact already exists: %s", outPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("error checking %s: %w", outPath, err)
	}

	// Build YAML frontmatter explicitly to ensure keys are present even when empty
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("email: ")
	b.WriteString(strings.TrimSpace(*email))
	b.WriteString("\n")
	b.WriteString("phone: ")
	b.WriteString(strings.TrimSpace(*phone))
	b.WriteString("\n")
	b.WriteString("last contact: ")
	b.WriteString(strings.TrimSpace(*last))
	b.WriteString("\n")
	b.WriteString("location: ")
	b.WriteString(strings.TrimSpace(*location))
	b.WriteString("\n")
	b.WriteString("---\n\n")

	if err := os.WriteFile(outPath, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("failed writing %s: %w", outPath, err)
	}
	fmt.Fprintf(os.Stdout, "Created %s\n", outPath)
	return nil
}

type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ",") }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func isInputFromPipe() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) == 0
}

func cmdNote(base string, args []string) error {
	fs := flag.NewFlagSet("note", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var msgs stringSlice
	fs.Var(&msgs, "m", "Note line (repeatable)")
	fs.Var(&msgs, "message", "Note line (repeatable)")
	file := fs.String("f", "", "Read note from file")
	fs.StringVar(file, "file", "", "Read note from file")
	readStdin := fs.Bool("stdin", false, "Read note from stdin")
	edit := fs.Bool("e", false, "Open $EDITOR to compose note")
	fs.BoolVar(edit, "edit", false, "Open $EDITOR to compose note")
	dateStr := fs.String("date", "", "Override date YYYY-MM-DD")
	prepend := fs.Bool("prepend", false, "Prepend note instead of append")
	touchLast := fs.Bool("touch", false, "Update last contact to today")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("note requires a name query: obrol note [flags] Name")
	}
	query := sanitizeName(rest)
	if query == "" {
		return fmt.Errorf("empty name after sanitization")
	}

	// Determine note content
	var content string
	switch {
	case len(msgs) > 0:
		content = strings.Join([]string(msgs), "\n")
	case strings.TrimSpace(*file) != "":
		b, err := os.ReadFile(strings.TrimSpace(*file))
		if err != nil {
			return fmt.Errorf("failed to read --file: %w", err)
		}
		content = string(b)
	case *readStdin || (len(msgs) == 0 && *file == "" && !*edit && isInputFromPipe()):
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("failed reading stdin: %w", err)
		}
		content = string(b)
	default:
		// Open editor
		editor := os.Getenv("EDITOR")
		if strings.TrimSpace(editor) == "" {
			editor = "vi"
		}
		tmp, err := os.CreateTemp("", "obrol-note-*.md")
		if err != nil {
			return fmt.Errorf("failed creating temp file: %w", err)
		}
		tmp.Close()
		cmd := exec.Command(editor, tmp.Name())
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			os.Remove(tmp.Name())
			return fmt.Errorf("editor failed: %w", err)
		}
		b, err := os.ReadFile(tmp.Name())
		os.Remove(tmp.Name())
		if err != nil {
			return fmt.Errorf("failed reading temp file: %w", err)
		}
		content = string(b)
	}

	content = strings.TrimRight(content, "\n\r ")
	if content == "" {
		return fmt.Errorf("note content is empty")
	}

	// Date handling
	var date string
	if strings.TrimSpace(*dateStr) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*dateStr)); err != nil {
			return fmt.Errorf("invalid --date, want YYYY-MM-DD: %v", err)
		}
		date = strings.TrimSpace(*dateStr)
	} else {
		date = time.Now().Format("2006-01-02")
	}

	contacts, err := scanContacts(base)
	if err != nil {
		return fmt.Errorf("failed scanning contacts: %w", err)
	}
	q := strings.ToLower(query)
	var matches []*internal.Contact
	for _, c := range contacts {
		if strings.Contains(strings.ToLower(c.Name), q) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return fmt.Errorf("no matching contact for query: %q", query)
	}
	if len(matches) > 1 {
		var names []string
		for _, m := range matches {
			names = append(names, m.Name)
		}
		return fmt.Errorf("multiple matches (%d): %s", len(matches), strings.Join(names, ", "))
	}

	target := matches[0]
	if err := appendNote(target.FilePath, date, content, *prepend); err != nil {
		return err
	}
	action := "Appended"
	if *prepend {
		action = "Prepended"
	}
	fmt.Fprintf(os.Stdout, "%s note to %s (%s)\n", action, target.Name, date)
	if *touchLast {
		today := time.Now().Format("2006-01-02")
		if err := updateContactFile(target.FilePath, "", "", "", today); err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "Touched %s (last contact: %s)\n", target.Name, today)
	}
	return nil
}

func appendNote(path, date, content string, prepend bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fm, body, err := splitFrontmatter(string(data))
	if err != nil {
		return err
	}
	// Trim existing body leading/trailing blank space
	body = trimBodyWhitespace(body)
	var b strings.Builder
	note := fmt.Sprintf("## %s\n\n%s\n\n", date, content)
	// Ensure a blank line before a newly inserted note when appending
	if prepend {
		b.WriteString(note)
		b.WriteString(body)
	} else {
		b.WriteString(body)
		if body != "" {
			b.WriteString("\n\n")
		}
		b.WriteString(note)
	}

	// Trim surrounding whitespace after modification
	newBody := trimBodyWhitespace(b.String())

	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString(fm)
	out.WriteString("\n---\n\n")
	out.WriteString(newBody)

	return os.WriteFile(path, []byte(out.String()), 0o644)
}

// scanContacts loads all contacts found under base.
func scanContacts(base string) ([]*internal.Contact, error) {
	var paths []string
	err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if isMarkdown(d.Name()) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var contacts []*internal.Contact
	for _, p := range paths {
		c, err := internal.LoadContactFromFile(p)
		if err != nil {
			continue
		}
		contacts = append(contacts, c)
	}
	return contacts, nil
}

func cmdUpdate(base string, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	email := fs.String("email", "", "New email")
	phone := fs.String("phone", "", "New phone")
	location := fs.String("location", "", "New location")
	last := fs.String("last-contact", "", "New last contact (YYYY-MM-DD)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("update requires a name query: obrol update [flags] Name")
	}
	query := sanitizeName(rest)
	if query == "" {
		return fmt.Errorf("empty name after sanitization")
	}

	if strings.TrimSpace(*last) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*last)); err != nil {
			return fmt.Errorf("invalid --last-contact, want YYYY-MM-DD: %v", err)
		}
	}

	contacts, err := scanContacts(base)
	if err != nil {
		return fmt.Errorf("failed scanning contacts: %w", err)
	}
	q := strings.ToLower(query)
	var matches []*internal.Contact
	for _, c := range contacts {
		if strings.Contains(strings.ToLower(c.Name), q) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return fmt.Errorf("no matching contact for query: %q", query)
	}
	if len(matches) > 1 {
		var names []string
		for _, m := range matches {
			names = append(names, m.Name)
		}
		return fmt.Errorf("multiple matches (%d): %s", len(matches), strings.Join(names, ", "))
	}
	target := matches[0]

	// Track which fields are being updated for a helpful message
	var updated []string
	if strings.TrimSpace(*email) != "" {
		updated = append(updated, "email")
	}
	if strings.TrimSpace(*phone) != "" {
		updated = append(updated, "phone")
	}
	if strings.TrimSpace(*location) != "" {
		updated = append(updated, "location")
	}
	if strings.TrimSpace(*last) != "" {
		updated = append(updated, "last contact")
	}

	if err := updateContactFile(target.FilePath, strings.TrimSpace(*email), strings.TrimSpace(*phone), strings.TrimSpace(*location), strings.TrimSpace(*last)); err != nil {
		return err
	}
	if len(updated) > 0 {
		fmt.Fprintf(os.Stdout, "Updated %s (%s)\n", target.Name, strings.Join(updated, ", "))
	} else {
		fmt.Fprintf(os.Stdout, "Updated %s\n", target.Name)
	}
	return nil
}

// cmdTouch updates a contact's last contact date to today.
func cmdTouch(base string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("touch requires a name query: obrol touch Name")
	}
	query := sanitizeName(args)
	if query == "" {
		return fmt.Errorf("empty name after sanitization")
	}

	contacts, err := scanContacts(base)
	if err != nil {
		return fmt.Errorf("failed scanning contacts: %w", err)
	}
	q := strings.ToLower(query)
	var matches []*internal.Contact
	for _, c := range contacts {
		if strings.Contains(strings.ToLower(c.Name), q) {
			matches = append(matches, c)
		}
	}
	if len(matches) == 0 {
		return fmt.Errorf("no matching contact for query: %q", query)
	}
	if len(matches) > 1 {
		var names []string
		for _, m := range matches {
			names = append(names, m.Name)
		}
		return fmt.Errorf("multiple matches (%d): %s", len(matches), strings.Join(names, ", "))
	}

	target := matches[0]
	today := time.Now().Format("2006-01-02")
	if err := updateContactFile(target.FilePath, "", "", "", today); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Touched %s (last contact: %s)\n", target.Name, today)
	return nil
}

// updateContactFile updates frontmatter keys and preserves body.
func updateContactFile(path string, newEmail, newPhone, newLocation, newLast string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fm, body, err := splitFrontmatter(string(data))
	if err != nil {
		return err
	}
	body = trimBodyWhitespace(body)
	var current struct {
		Email       string `yaml:"email"`
		Phone       string `yaml:"phone"`
		LastContact string `yaml:"last contact"`
		Location    string `yaml:"location"`
	}
	if err := yaml.Unmarshal([]byte(fm), &current); err != nil {
		return fmt.Errorf("failed to parse YAML frontmatter: %w", err)
	}
	if newEmail != "" {
		current.Email = newEmail
	}
	if newPhone != "" {
		current.Phone = newPhone
	}
	if newLocation != "" {
		current.Location = newLocation
	}
	if newLast != "" {
		current.LastContact = newLast
	}

	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("email: ")
	b.WriteString(current.Email)
	b.WriteString("\n")
	b.WriteString("phone: ")
	b.WriteString(current.Phone)
	b.WriteString("\n")
	b.WriteString("last contact: ")
	b.WriteString(current.LastContact)
	b.WriteString("\n")
	b.WriteString("location: ")
	b.WriteString(current.Location)
	b.WriteString("\n")
	b.WriteString("---\n\n")
	b.WriteString(body)

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// splitFrontmatter extracts frontmatter content and the remaining body.
func splitFrontmatter(s string) (frontmatter string, body string, err error) {
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", fmt.Errorf("file does not start with YAML frontmatter '---'")
	}
	var fmLines []string
	i := 1
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			i++ // skip closing ---
			break
		}
		fmLines = append(fmLines, lines[i])
	}
	body = strings.Join(lines[i:], "\n")
	return strings.Join(fmLines, "\n"), body, nil
}

// trimBodyWhitespace removes leading and trailing empty/whitespace-only lines
// from a Markdown body without altering internal indentation.
func trimBodyWhitespace(s string) string {
	lines := strings.Split(s, "\n")
	start := 0
	end := len(lines)
	for start < end && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return strings.Join(lines[start:end], "\n")
}
