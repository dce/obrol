package internal

import (
    "bufio"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "time"

    yaml "gopkg.in/yaml.v3"
)

// Contact represents a single contact stored in a Markdown file
// with a YAML frontmatter block.
// The filename (without extension) is treated as the contact's Name.
// Example frontmatter:
// ---
// email: user@example.com
// last contact: 2025-09-30
// location: NC
// ---
type Contact struct {
    Name        string    // from filename (basename without extension)
    Email       string
    LastContact time.Time
    Location    string
    FilePath    string
}

type contactFrontmatter struct {
    Email       string `yaml:"email"`
    LastContact string `yaml:"last contact"`
    Location    string `yaml:"location"`
}

var (
    errNoFrontmatter = errors.New("file does not start with YAML frontmatter '---'")
)

// LoadContactFromFile reads a Markdown file, parses YAML frontmatter, and
// constructs a Contact. The file must begin with a frontmatter block
// delimited by lines containing only '---'.
func LoadContactFromFile(path string) (*Contact, error) {
    f, err := os.Open(path)
    if err != nil {
        return nil, err
    }
    defer f.Close()

    fmBytes, err := readFrontmatter(f)
    if err != nil {
        return nil, err
    }

    var fm contactFrontmatter
    if err := yaml.Unmarshal(fmBytes, &fm); err != nil {
        return nil, fmt.Errorf("failed to parse frontmatter: %w", err)
    }

    // Required fields and parsing
    if strings.TrimSpace(fm.Email) == "" {
        return nil, errors.New("frontmatter missing required 'email'")
    }
    if strings.TrimSpace(fm.LastContact) == "" {
        return nil, errors.New("frontmatter missing required 'last contact'")
    }

    lc, err := time.Parse("2006-01-02", strings.TrimSpace(fm.LastContact))
    if err != nil {
        return nil, fmt.Errorf("invalid 'last contact' date, want YYYY-MM-DD: %w", err)
    }

    name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

    c := &Contact{
        Name:        name,
        Email:       strings.TrimSpace(fm.Email),
        LastContact: lc,
        Location:    strings.TrimSpace(fm.Location),
        FilePath:    path,
    }
    return c, nil
}

// readFrontmatter reads a leading YAML frontmatter block from r and returns its bytes.
// A valid frontmatter starts at the first line with exactly '---' and ends at a line with exactly '---'.
func readFrontmatter(r io.Reader) ([]byte, error) {
    s := bufio.NewScanner(r)
    if !s.Scan() {
        if err := s.Err(); err != nil {
            return nil, err
        }
        return nil, errNoFrontmatter
    }
    first := strings.TrimSpace(s.Text())
    if first != "---" {
        return nil, errNoFrontmatter
    }

    var lines []string
    for s.Scan() {
        line := s.Text()
        if strings.TrimSpace(line) == "---" {
            // end of frontmatter
            break
        }
        lines = append(lines, line)
    }
    if err := s.Err(); err != nil {
        return nil, err
    }
    return []byte(strings.Join(lines, "\n")), nil
}

