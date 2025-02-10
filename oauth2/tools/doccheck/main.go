// Package main provides a documentation validation tool for the OAuth2 module.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// Command line flags
	dir        = flag.String("dir", ".", "directory to scan")
	verbose    = flag.Bool("v", false, "verbose output")
	strict     = flag.Bool("strict", false, "strict mode")
	ignoreFile = flag.String("ignore", "", "file containing patterns to ignore")

	// Documentation patterns
	packageDocRegex    = regexp.MustCompile(`(?s)^Package \w+ .*`)
	exampleRegex      = regexp.MustCompile(`(?s)Example:.*`)
	securityRegex     = regexp.MustCompile(`(?s)Security considerations?:.*`)
	parameterRegex    = regexp.MustCompile(`(?s)Parameters?:.*`)
	returnsRegex      = regexp.MustCompile(`(?s)Returns?:.*`)
	errorRegex        = regexp.MustCompile(`(?s)(Possible )?[Ee]rrors?:.*`)
)

// Issue represents a documentation issue
type Issue struct {
	File     string
	Line     int
	Message  string
	Severity string
}

// Checker performs documentation validation
type Checker struct {
	issues     []Issue
	ignores    []string
	strictMode bool
	verbose    bool
}

// NewChecker creates a new documentation checker
func NewChecker(ignores []string, strict, verbose bool) *Checker {
	return &Checker{
		issues:     make([]Issue, 0),
		ignores:    ignores,
		strictMode: strict,
		verbose:    verbose,
	}
}

// Check validates documentation in a directory
func (c *Checker) Check(dir string) error {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, nil, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("failed to parse directory: %w", err)
	}

	for _, pkg := range pkgs {
		if err := c.checkPackage(fset, pkg); err != nil {
			return err
		}
	}

	return nil
}

// checkPackage validates a package's documentation
func (c *Checker) checkPackage(fset *token.FileSet, pkg *ast.Package) error {
	// Check package documentation
	pkgDoc := doc.New(pkg, ".", 0)
	if !packageDocRegex.MatchString(pkgDoc.Doc) {
		c.addIssue(fset.Position(pkg.Files[pkg.Name+".go"].Package), "Missing or invalid package documentation", "error")
	}

	// Check declarations
	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.FuncDecl:
				c.checkFunction(fset, node)
			case *ast.GenDecl:
				c.checkDeclaration(fset, node)
			}
			return true
		})
	}

	return nil
}

// checkFunction validates a function's documentation
func (c *Checker) checkFunction(fset *token.FileSet, fn *ast.FuncDecl) {
	if !ast.IsExported(fn.Name.Name) {
		return // Skip unexported functions
	}

	pos := fset.Position(fn.Pos())
	doc := fn.Doc.Text()

	if doc == "" {
		c.addIssue(pos, fmt.Sprintf("Exported function %s missing documentation", fn.Name), "error")
		return
	}

	// Check function documentation requirements
	if fn.Type.Params.NumFields() > 0 && !parameterRegex.MatchString(doc) {
		c.addIssue(pos, fmt.Sprintf("Function %s missing parameter documentation", fn.Name), "warning")
	}

	if fn.Type.Results != nil && fn.Type.Results.NumFields() > 0 && !returnsRegex.MatchString(doc) {
		c.addIssue(pos, fmt.Sprintf("Function %s missing return value documentation", fn.Name), "warning")
	}

	// Check for examples in complex functions
	if isComplexFunction(fn) && !exampleRegex.MatchString(doc) {
		c.addIssue(pos, fmt.Sprintf("Complex function %s missing usage example", fn.Name), "warning")
	}

	// Check security-related functions
	if isSecurityFunction(fn) && !securityRegex.MatchString(doc) {
		c.addIssue(pos, fmt.Sprintf("Security function %s missing security considerations", fn.Name), "error")
	}
}

// checkDeclaration validates a declaration's documentation
func (c *Checker) checkDeclaration(fset *token.FileSet, decl *ast.GenDecl) {
	if !shouldCheckDecl(decl) {
		return
	}

	pos := fset.Position(decl.Pos())
	doc := decl.Doc.Text()

	if doc == "" {
		for _, spec := range decl.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if ast.IsExported(s.Name.Name) {
					c.addIssue(pos, fmt.Sprintf("Exported type %s missing documentation", s.Name), "error")
				}
			case *ast.ValueSpec:
				for _, name := range s.Names {
					if ast.IsExported(name.Name) {
						c.addIssue(pos, fmt.Sprintf("Exported value %s missing documentation", name), "error")
					}
				}
			}
		}
	}
}

// addIssue adds a documentation issue
func (c *Checker) addIssue(pos token.Position, msg, severity string) {
	if c.isIgnored(pos.Filename) {
		return
	}

	issue := Issue{
		File:     pos.Filename,
		Line:     pos.Line,
		Message:  msg,
		Severity: severity,
	}

	if c.verbose {
		fmt.Printf("%s:%d: %s (%s)\n", issue.File, issue.Line, issue.Message, issue.Severity)
	}

	c.issues = append(c.issues, issue)
}

// isIgnored checks if a file should be ignored
func (c *Checker) isIgnored(file string) bool {
	for _, pattern := range c.ignores {
		if matched, _ := filepath.Match(pattern, filepath.Base(file)); matched {
			return true
		}
	}
	return false
}

// GetIssues returns all documentation issues
func (c *Checker) GetIssues() []Issue {
	return c.issues
}

// Helper functions

func isComplexFunction(fn *ast.FuncDecl) bool {
	// Consider a function complex if it:
	// - Has multiple parameters
	// - Has multiple return values
	// - Has a receiver
	// - Has a complex type
	return fn.Type.Params.NumFields() > 1 ||
		(fn.Type.Results != nil && fn.Type.Results.NumFields() > 1) ||
		fn.Recv != nil ||
		hasComplexTypes(fn)
}

func isSecurityFunction(fn *ast.FuncDecl) bool {
	// Check if function name or doc contains security-related terms
	name := strings.ToLower(fn.Name.Name)
	doc := strings.ToLower(fn.Doc.Text())
	
	securityTerms := []string{
		"auth", "token", "crypt", "secure", "sign",
		"verify", "validate", "permission", "access",
	}

	for _, term := range securityTerms {
		if strings.Contains(name, term) || strings.Contains(doc, term) {
			return true
		}
	}
	return false
}

func hasComplexTypes(fn *ast.FuncDecl) bool {
	// Check if function uses interfaces, maps, or channels
	complexType := false
	ast.Inspect(fn.Type, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.InterfaceType, *ast.MapType, *ast.ChanType:
			complexType = true
			return false
		}
		return true
	})
	return complexType
}

func shouldCheckDecl(decl *ast.GenDecl) bool {
	return decl.Tok == token.TYPE || decl.Tok == token.CONST || decl.Tok == token.VAR
}

func main() {
	flag.Parse()

	// Load ignore patterns
	var ignores []string
	if *ignoreFile != "" {
		content, err := os.ReadFile(*ignoreFile)
		if err != nil {
			log.Fatalf("Failed to read ignore file: %v", err)
		}
		ignores = strings.Split(string(content), "\n")
	}

	// Create and run checker
	checker := NewChecker(ignores, *strict, *verbose)
	if err := checker.Check(*dir); err != nil {
		log.Fatalf("Documentation check failed: %v", err)
	}

	// Report results
	issues := checker.GetIssues()
	if len(issues) > 0 {
		fmt.Printf("Found %d documentation issues\n", len(issues))
		if *strict {
			os.Exit(1)
		}
	} else {
		fmt.Println("No documentation issues found")
	}
}