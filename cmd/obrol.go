package main

import (
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "sort"
    "strings"
    "text/tabwriter"
    "time"

    "github.com/pelletier/go-toml/v2"
    "obrol/internal"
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
    fmt.Fprintf(os.Stderr, "    --location string      Location\n")
    fmt.Fprintf(os.Stderr, "    --last-contact string  Last contact date (YYYY-MM-DD)\n")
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
    fmt.Fprintln(tw, "Name\tLast Contact\tEmail\tLocation")
    for _, c := range contacts {
        last := ""
        if !c.LastContact.IsZero() {
            last = c.LastContact.Format("2006-01-02")
        }
        fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", c.Name, last, c.Email, c.Location)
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
