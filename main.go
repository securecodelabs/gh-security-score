package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/go-github/v80/github"
	"golang.org/x/oauth2"
)

const version = "0.1.0"

// SecurityMetric represents a single security indicator
type SecurityMetric struct {
	Name        string
	Description string
	Score       float64
	MaxScore    float64
	Status      string
	Details     string
}

// SecurityReport contains all metrics and the final score
type SecurityReport struct {
	Owner       string
	Repo        string
	Metrics     []SecurityMetric
	TotalScore  float64
	MaxScore    float64
	GeneratedAt time.Time
}

// MetricChecker interface for implementing security checks
type MetricChecker interface {
	Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error)
}

// RecentActivityChecker checks for recent commits and activity
type RecentActivityChecker struct{}

// Check implements MetricChecker for RecentActivityChecker
func (c *RecentActivityChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Recent Activity",
		Description: "Checks if repository has recent commits (within 6 months)",
		MaxScore:    1.0,
	}

	// Get repository info
	repoInfo, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository info: %v", err)
	}

	if repoInfo.PushedAt == nil {
		metric.Status = "Unknown"
		metric.Score = 0.0
		metric.Details = "Cannot determine last activity"
		return metric, nil
	}

	lastPush := repoInfo.PushedAt.Time
	daysSinceLastPush := time.Since(lastPush).Hours() / 24

	if daysSinceLastPush <= 30 {
		metric.Status = "Very Active"
		metric.Score = 1.0
		metric.Details = fmt.Sprintf("Last commit %.0f days ago", daysSinceLastPush)
	} else if daysSinceLastPush <= 90 {
		metric.Status = "Active"
		metric.Score = 0.8
		metric.Details = fmt.Sprintf("Last commit %.0f days ago", daysSinceLastPush)
	} else if daysSinceLastPush <= 180 {
		metric.Status = "Moderate"
		metric.Score = 0.5
		metric.Details = fmt.Sprintf("Last commit %.0f days ago", daysSinceLastPush)
	} else {
		metric.Status = "Stale"
		metric.Score = 0.0
		metric.Details = fmt.Sprintf("Last commit %.0f days ago", daysSinceLastPush)
	}
	return metric, nil
}

// ArchiveStatusChecker checks if repository is archived
type ArchiveStatusChecker struct{}

// Check implements MetricChecker for ArchiveStatusChecker
func (c *ArchiveStatusChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Archive Status",
		Description: "Checks if repository is archived (read-only)",
		MaxScore:    1.0,
	}

	// Get repository info
	repoInfo, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository info: %v", err)
	}

	if repoInfo.GetArchived() {
		metric.Status = "Archived"
		metric.Score = 0.0
		metric.Details = "Repository is archived and no longer maintained"
	} else {
		metric.Status = "Active"
		metric.Score = 1.0
		metric.Details = "Repository is actively maintained"
	}
	return metric, nil
}

// DocumentationQualityChecker checks for essential documentation files
type DocumentationQualityChecker struct{}

// Check implements MetricChecker for DocumentationQualityChecker
func (c *DocumentationQualityChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Documentation Quality",
		Description: "Checks for README, CONTRIBUTING, and LICENSE files",
		MaxScore:    1.0,
	}

	files := map[string]bool{
		"README.md":       false,
		"CONTRIBUTING.md": false,
		"LICENSE":         false,
	}

	// Check root directory
	_, dirContent, _, err := client.Repositories.GetContents(ctx, owner, repo, "", nil)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository contents: %v", err)
	}

	for _, content := range dirContent {
		name := content.GetName()
		if _, exists := files[name]; exists {
			files[name] = true
		}
		// Also check for README variants
		if strings.HasPrefix(strings.ToUpper(name), "README") {
			files["README.md"] = true
		}
		// Check for LICENSE variants
		if strings.HasPrefix(strings.ToUpper(name), "LICENSE") || strings.HasPrefix(strings.ToUpper(name), "COPYING") {
			files["LICENSE"] = true
		}
	}

	foundCount := 0
	var foundFiles []string
	for file, found := range files {
		if found {
			foundCount++
			foundFiles = append(foundFiles, file)
		}
	}

	metric.Score = float64(foundCount) / float64(len(files))
	if foundCount == len(files) {
		metric.Status = "Excellent"
		metric.Details = "All essential documentation files present"
	} else if foundCount >= 2 {
		metric.Status = "Good"
		metric.Details = fmt.Sprintf("%d/3 documentation files found", foundCount)
	} else if foundCount == 1 {
		metric.Status = "Basic"
		metric.Details = fmt.Sprintf("%d/3 documentation files found", foundCount)
	} else {
		metric.Status = "Poor"
		metric.Details = "Missing essential documentation"
	}
	return metric, nil
}

// CIWorkflowChecker checks for CI/CD workflow presence
type CIWorkflowChecker struct{}

// Check implements MetricChecker for CIWorkflowChecker
func (c *CIWorkflowChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "CI/CD Workflow",
		Description: "Checks for GitHub Actions or other CI workflows",
		MaxScore:    1.0,
	}

	// Check for .github/workflows directory
	_, workflows, resp, err := client.Repositories.GetContents(ctx, owner, repo, ".github/workflows", nil)
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			// Check for other CI configs
			ciFiles := []string{".travis.yml", ".circleci/config.yml", "Jenkinsfile", ".gitlab-ci.yml", "azure-pipelines.yml"}
			for _, file := range ciFiles {
				_, _, resp, err := client.Repositories.GetContents(ctx, owner, repo, file, nil)
				if err == nil {
					metric.Status = "Present"
					metric.Score = 0.8
					metric.Details = fmt.Sprintf("CI configuration found: %s", file)
					return metric, nil
				}
				if resp != nil && resp.StatusCode != 404 {
					break
				}
			}
			metric.Status = "Not Found"
			metric.Score = 0.0
			metric.Details = "No CI/CD workflow detected"
			return metric, nil
		}
		return metric, fmt.Errorf("failed to check workflows: %v", err)
	}

	workflowCount := len(workflows)
	if workflowCount == 0 {
		metric.Status = "Empty"
		metric.Score = 0.0
		metric.Details = "Workflows directory exists but is empty"
	} else if workflowCount >= 2 {
		metric.Status = "Excellent"
		metric.Score = 1.0
		metric.Details = fmt.Sprintf("%d GitHub Actions workflow(s) found", workflowCount)
	} else {
		metric.Status = "Present"
		metric.Score = 0.8
		metric.Details = "1 GitHub Actions workflow found"
	}
	return metric, nil
}

// OpenIssuesRatioChecker measures ratio of open vs closed issues
type OpenIssuesRatioChecker struct{}

// Check implements MetricChecker for OpenIssuesRatioChecker
func (c *OpenIssuesRatioChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Open Issues Ratio",
		Description: "Measures ratio of open vs closed issues (project health)",
		MaxScore:    1.0,
	}

	// Get repository info which includes issue counts
	repoInfo, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository info: %v", err)
	}

	openIssues := repoInfo.GetOpenIssuesCount()

	// Get closed issues count (approximate by listing recent closed issues)
	closedOpts := &github.IssueListByRepoOptions{
		State: "closed",
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}
	closedIssuesList, _, err := client.Issues.ListByRepo(ctx, owner, repo, closedOpts)
	if err != nil {
		return metric, fmt.Errorf("failed to list closed issues: %v", err)
	}

	// Count only actual issues, not PRs
	closedIssues := 0
	for _, issue := range closedIssuesList {
		if issue.PullRequestLinks == nil {
			closedIssues++
		}
	}

	totalIssues := openIssues + closedIssues
	if totalIssues == 0 {
		metric.Status = "No Issues"
		metric.Score = 0.5
		metric.Details = "No issues found to analyze"
		return metric, nil
	}

	openRatio := float64(openIssues) / float64(totalIssues) * 100

	metric.Details = fmt.Sprintf("%.1f%% open (%d open, %d+ closed)", openRatio, openIssues, closedIssues)

	if openRatio <= 20 {
		metric.Status = "Excellent"
		metric.Score = 1.0
	} else if openRatio <= 40 {
		metric.Status = "Good"
		metric.Score = 0.8
	} else if openRatio <= 60 {
		metric.Status = "Fair"
		metric.Score = 0.6
	} else if openRatio <= 80 {
		metric.Status = "Poor"
		metric.Score = 0.3
	} else {
		metric.Status = "Critical"
		metric.Score = 0.0
	}
	return metric, nil
}

// DependencyVulnerabilityChecker checks for known vulnerabilities in dependencies
type DependencyVulnerabilityChecker struct{}

// OSVResponse represents the response from OSV.dev API
type OSVResponse struct {
	Vulns []OSVVulnerability `json:"vulns"`
}

// OSVVulnerability represents a vulnerability from OSV.dev
type OSVVulnerability struct {
	ID       string `json:"id"`
	Summary  string `json:"summary"`
	Severity []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
}

// Check implements MetricChecker for DependencyVulnerabilityChecker
func (c *DependencyVulnerabilityChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Dependency Vulnerabilities",
		Description: "Checks for known vulnerabilities in dependencies using OSV.dev",
		MaxScore:    1.0,
	}

	// Detect dependency files and their ecosystems
	dependencyFiles := map[string]string{
		"package.json":     "npm",
		"go.mod":           "Go",
		"requirements.txt": "PyPI",
		"Gemfile":          "RubyGems",
		"pom.xml":          "Maven",
		"Cargo.toml":       "crates.io",
		"composer.json":    "Packagist",
	}

	vulnerabilities := []string{}
	filesChecked := 0

	fmt.Printf("   Scanning for dependency files...\n")

	for file, ecosystem := range dependencyFiles {
		content, _, resp, err := client.Repositories.GetContents(ctx, owner, repo, file, nil)
		if err != nil {
			if resp != nil && resp.StatusCode == 404 {
				continue // File doesn't exist, skip
			}
			continue // Other error, skip
		}

		filesChecked++
		fmt.Printf("   Found %s (%s ecosystem), checking vulnerabilities...\n", file, ecosystem)

		// Get file content
		if content.Content == nil {
			continue
		}

		fileContent, err := content.GetContent()
		if err != nil {
			continue
		}

		// Parse and check dependencies based on ecosystem
		vulns, totalPkgs, scannedPkgs, err := c.checkDependencies(ctx, fileContent, ecosystem, file)
		if err != nil {
			// Continue even if one ecosystem fails
			continue
		}

		vulnerabilities = append(vulnerabilities, vulns...)
		fmt.Printf("      Scanned %d/%d packages\n", scannedPkgs, totalPkgs)
	}

	fmt.Printf("   Dependency scan complete.\n\n")

	if filesChecked == 0 {
		metric.Status = "No Dependencies"
		metric.Score = 0.5
		metric.Details = "No dependency files found to analyze"
		return metric, nil
	}

	vulnCount := len(vulnerabilities)
	if vulnCount == 0 {
		metric.Status = "Clean"
		metric.Score = 1.0
		metric.Details = fmt.Sprintf("No HIGH or CRITICAL vulnerabilities found (%d dependency file(s) checked)", filesChecked)
	} else if vulnCount <= 2 {
		metric.Status = "Low Risk"
		metric.Score = 0.7
		metric.Details = fmt.Sprintf("%d HIGH/CRITICAL vulnerable package(s) found", vulnCount)
	} else if vulnCount <= 5 {
		metric.Status = "Medium Risk"
		metric.Score = 0.4
		metric.Details = fmt.Sprintf("%d HIGH/CRITICAL vulnerable package(s) found", vulnCount)
	} else {
		metric.Status = "High Risk"
		metric.Score = 0.0
		metric.Details = fmt.Sprintf("%d HIGH/CRITICAL vulnerable package(s) found", vulnCount)
	}

	return metric, nil
}

// checkDependencies queries OSV.dev for vulnerabilities
func (c *DependencyVulnerabilityChecker) checkDependencies(ctx context.Context, content, ecosystem, filename string) ([]string, int, int, error) {
	vulnerabilities := []string{}

	// Parse dependencies based on file type
	var packages []struct {
		Name    string
		Version string
	}

	// Simple parsing for demonstration - in production, use proper parsers
	if filename == "go.mod" {
		lines := strings.Split(content, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "github.com/") || strings.HasPrefix(line, "golang.org/") {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					packages = append(packages, struct {
						Name    string
						Version string
					}{Name: parts[0], Version: parts[1]})
				}
			}
		}
	} else if filename == "package.json" {
		// For package.json, we'd need to parse JSON properly
		// This is a simplified version - just check if file exists
		// In production, parse JSON and extract dependencies
		return vulnerabilities, 0, 0, nil
	}

	totalPackages := len(packages)
	// Limit checks to avoid rate limiting
	checkLimit := 100
	scannedPackages := 0
	for i, pkg := range packages {
		if i >= checkLimit {
			break
		}
		scannedPackages++

		// Query OSV.dev API
		vulnInfo, err := c.queryOSV(ctx, pkg.Name, pkg.Version, ecosystem)
		if err != nil {
			continue // Skip on error
		}

		if vulnInfo != "" {
			fmt.Printf("      ⚠️  %s\n", vulnInfo)
			vulnerabilities = append(vulnerabilities, pkg.Name)
		}

		// Small delay to avoid rate limiting
		time.Sleep(100 * time.Millisecond)
	}

	return vulnerabilities, totalPackages, scannedPackages, nil
}

// queryOSV queries the OSV.dev API for a specific package
func (c *DependencyVulnerabilityChecker) queryOSV(ctx context.Context, packageName, version, ecosystem string) (string, error) {
	url := "https://api.osv.dev/v1/query"

	payload := map[string]interface{}{
		"package": map[string]string{
			"name":      packageName,
			"ecosystem": ecosystem,
		},
	}

	if version != "" && !strings.HasPrefix(version, "v") {
		payload["version"] = version
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(jsonData)))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Timeout: 5 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", nil // No vulnerabilities or error
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var osvResp OSVResponse
	if err := json.Unmarshal(body, &osvResp); err != nil {
		return "", err
	}

	if len(osvResp.Vulns) == 0 {
		return "", nil
	}

	// Build vulnerability info string
	vuln := osvResp.Vulns[0] // Use first vulnerability

	// Add severity and CVSS information if available
	severityInfo := ""
	cvssScore := ""

	// Try to get CVSS score from severity field
	for _, sev := range vuln.Severity {
		if sev.Type == "CVSS_V3" && sev.Score != "" {
			// Parse CVSS score from vector string (e.g., "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H")
			// Extract base score if it's in the format, otherwise try to parse the vector
			if strings.Contains(sev.Score, "/") {
				// It's a CVSS vector, we can estimate severity from metrics
				if strings.Contains(sev.Score, "C:H") || strings.Contains(sev.Score, "I:H") || strings.Contains(sev.Score, "A:H") {
					severityInfo = "HIGH"
				} else if strings.Contains(sev.Score, "C:L") || strings.Contains(sev.Score, "I:L") || strings.Contains(sev.Score, "A:L") {
					severityInfo = "MEDIUM"
				} else {
					severityInfo = "LOW"
				}
			} else {
				// It might be just a score
				cvssScore = sev.Score
			}
			break
		}
	}

	// Check database_specific for severity
	if vuln.DatabaseSpecific.Severity != "" {
		severityInfo = vuln.DatabaseSpecific.Severity
	}

	// Only return info for HIGH or CRITICAL vulnerabilities
	severityUpper := strings.ToUpper(severityInfo)
	if severityUpper != "HIGH" && severityUpper != "CRITICAL" {
		return "", nil // Skip non-high/critical vulnerabilities
	}

	info := fmt.Sprintf("Vulnerability in %s@%s: %s", packageName, version, vuln.ID)

	// Build the info string
	if severityInfo != "" && cvssScore != "" {
		info += fmt.Sprintf(" [%s, CVSS: %s]", severityInfo, cvssScore)
	} else if severityInfo != "" {
		info += fmt.Sprintf(" [%s]", severityInfo)
	} else if cvssScore != "" {
		info += fmt.Sprintf(" [CVSS: %s]", cvssScore)
	}

	// Add count if multiple vulnerabilities
	if len(osvResp.Vulns) > 1 {
		info += fmt.Sprintf(" (+%d more)", len(osvResp.Vulns)-1)
	}

	return info, nil
}

// SecurityPolicyChecker checks for SECURITY.md file
type SecurityPolicyChecker struct{}

// Check implements MetricChecker for SecurityPolicyChecker
func (c *SecurityPolicyChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Security Policy",
		Description: "Checks for SECURITY.md file",
		MaxScore:    1.0,
	}

	// Check for SECURITY.md in common locations
	locations := []string{"SECURITY.md", ".github/SECURITY.md", "docs/SECURITY.md"}
	found := false
	foundPath := ""

	for _, path := range locations {
		_, _, resp, err := client.Repositories.GetContents(ctx, owner, repo, path, nil)
		if err == nil {
			found = true
			foundPath = path
			break
		}
		if resp != nil && resp.StatusCode != 404 {
			// Some error other than not found
			continue
		}
	}

	if found {
		metric.Status = "Present"
		metric.Score = 1.0
		metric.Details = fmt.Sprintf("Security policy found at %s", foundPath)
	} else {
		metric.Status = "Missing"
		metric.Score = 0.0
		metric.Details = "No SECURITY.md file found"
	}
	return metric, nil
}

// GitHubDirectoryChecker analyzes .github directory for security configurations
type GitHubDirectoryChecker struct{}

// Check implements MetricChecker for GitHubDirectoryChecker
func (c *GitHubDirectoryChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        ".github Directory Analysis",
		Description: "Analyzes .github directory for security and automation configurations",
		MaxScore:    1.0,
	}

	// Check for .github directory
	_, contents, resp, err := client.Repositories.GetContents(ctx, owner, repo, ".github", nil)
	if err != nil {
		if resp != nil && resp.StatusCode == 404 {
			metric.Status = "Not Found"
			metric.Score = 0.0
			metric.Details = "No .github directory found"
			return metric, nil
		}
		return metric, fmt.Errorf("failed to check .github directory: %v", err)
	}

	// Track found configurations
	foundItems := []string{}
	var details []string

	// Check for specific files and directories
	checks := map[string]string{
		"dependabot.yml":        "Dependabot config",
		"dependabot.yaml":       "Dependabot config",
		"workflows":             "GitHub Actions workflows",
		"CODEOWNERS":            "Code owners",
		"SECURITY.md":           "Security policy",
		"ISSUE_TEMPLATE":        "Issue templates",
		"PULL_REQUEST_TEMPLATE": "PR template",
		"FUNDING.yml":           "Funding config",
	}

	for _, content := range contents {
		name := content.GetName()
		if desc, exists := checks[name]; exists {
			foundItems = append(foundItems, desc)

			// Get more details for specific items
			if name == "workflows" && content.GetType() == "dir" {
				_, workflows, _, err := client.Repositories.GetContents(ctx, owner, repo, ".github/workflows", nil)
				if err == nil {
					details = append(details, fmt.Sprintf("%d workflow(s)", len(workflows)))
				}
			} else if strings.HasPrefix(name, "dependabot.y") {
				details = append(details, "Dependabot configured")
			} else if name == "CODEOWNERS" {
				details = append(details, "Code ownership defined")
			}
		}
	}

	foundCount := len(foundItems)
	if foundCount == 0 {
		metric.Status = "Basic"
		metric.Score = 0.2
		metric.Details = ".github directory exists but minimal configuration"
		return metric, nil
	}

	// Calculate score based on found items
	score := float64(foundCount) / 5.0 // Normalize to max 1.0 (5+ items = full score)
	if score > 1.0 {
		score = 1.0
	}

	metric.Score = score
	if foundCount >= 5 {
		metric.Status = "Excellent"
		metric.Details = fmt.Sprintf("Well configured: %s", strings.Join(foundItems, ", "))
	} else if foundCount >= 3 {
		metric.Status = "Good"
		metric.Details = fmt.Sprintf("Found: %s", strings.Join(foundItems, ", "))
	} else if foundCount >= 1 {
		metric.Status = "Basic"
		metric.Details = fmt.Sprintf("Found: %s", strings.Join(foundItems, ", "))
	}

	if len(details) > 0 {
		metric.Details += fmt.Sprintf(" (%s)", strings.Join(details, ", "))
	}

	return metric, nil
}

// BranchProtectionChecker checks branch protection rules
type BranchProtectionChecker struct{}

// Check implements MetricChecker for BranchProtectionChecker
func (c *BranchProtectionChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Branch Protection",
		Description: "Checks if default branch requires PR reviews and signed commits",
		MaxScore:    1.0,
	}

	// Get repository to find default branch
	repoInfo, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository info: %v", err)
	}

	defaultBranch := repoInfo.GetDefaultBranch()
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	// Get branch protection
	protection, resp, err := client.Repositories.GetBranchProtection(ctx, owner, repo, defaultBranch)
	if err != nil {
		// Check if it's an authentication/permission error (403)
		if resp != nil && resp.StatusCode == 403 {
			metric.Status = "Unknown"
			metric.Score = 0.5
			metric.Details = fmt.Sprintf("Cannot check branch protection (requires authentication or admin access)")
			return metric, nil
		}
		// 404 means no protection rules
		if resp != nil && resp.StatusCode == 404 {
			metric.Status = "Not Protected"
			metric.Score = 0.0
			metric.Details = fmt.Sprintf("Branch '%s' has no protection rules", defaultBranch)
			return metric, nil
		}
		// Try to check if branch even exists
		_, _, branchErr := client.Repositories.GetBranch(ctx, owner, repo, defaultBranch, 0)
		if branchErr != nil {
			metric.Status = "Unknown"
			metric.Score = 0.5
			metric.Details = fmt.Sprintf("Cannot access branch '%s' information", defaultBranch)
			return metric, nil
		}
		return metric, fmt.Errorf("failed to get branch protection: %v", err)
	}

	// Check various protection features
	requiresPRReviews := protection.RequiredPullRequestReviews != nil
	requiresSignedCommits := protection.RequiredSignatures != nil &&
		protection.RequiredSignatures.Enabled != nil &&
		*protection.RequiredSignatures.Enabled
	requiresStatusChecks := protection.RequiredStatusChecks != nil
	enforceAdmins := protection.EnforceAdmins != nil && protection.EnforceAdmins.Enabled

	// Build protection details
	var protections []string
	if requiresPRReviews {
		protections = append(protections, "PR reviews")
	}
	if requiresSignedCommits {
		protections = append(protections, "signed commits")
	}
	if requiresStatusChecks {
		protections = append(protections, "status checks")
	}
	if enforceAdmins {
		protections = append(protections, "admin enforcement")
	}

	protectionCount := len(protections)

	if requiresPRReviews && requiresSignedCommits {
		metric.Status = "Fully Protected"
		metric.Score = 1.0
		metric.Details = fmt.Sprintf("Branch '%s' has strong protection: %s", defaultBranch, strings.Join(protections, ", "))
	} else if protectionCount >= 2 {
		metric.Status = "Well Protected"
		metric.Score = 0.7
		metric.Details = fmt.Sprintf("Branch '%s' protection: %s", defaultBranch, strings.Join(protections, ", "))
	} else if protectionCount == 1 {
		metric.Status = "Partially Protected"
		metric.Score = 0.5
		metric.Details = fmt.Sprintf("Branch '%s' protection: %s", defaultBranch, strings.Join(protections, ", "))
	} else {
		metric.Status = "Weakly Protected"
		metric.Score = 0.25
		metric.Details = fmt.Sprintf("Branch '%s' protection exists but with minimal rules", defaultBranch)
	}
	return metric, nil
}

// IssueResponseTimeChecker calculates average issue response time
type IssueResponseTimeChecker struct{}

// Check implements MetricChecker for IssueResponseTimeChecker
func (c *IssueResponseTimeChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Issue Response Time",
		Description: "Measures average time to first response on issues",
		MaxScore:    1.0,
	}

	// Get recent closed issues
	opts := &github.IssueListByRepoOptions{
		State:     "closed",
		Sort:      "updated",
		Direction: "desc",
		ListOptions: github.ListOptions{
			PerPage: 30,
		},
	}
	issues, _, err := client.Issues.ListByRepo(ctx, owner, repo, opts)
	if err != nil {
		return metric, fmt.Errorf("failed to list issues: %v", err)
	}

	var totalDuration time.Duration
	count := 0

	for _, issue := range issues {
		if issue.PullRequestLinks != nil {
			continue // Skip pull requests
		}

		// Get issue comments
		comments, _, err := client.Issues.ListComments(ctx, owner, repo, issue.GetNumber(), nil)
		if err != nil || len(comments) == 0 {
			continue
		}

		// Find first comment not by issue author
		for _, comment := range comments {
			if comment.User.GetLogin() != issue.User.GetLogin() {
				duration := comment.CreatedAt.Sub(issue.GetCreatedAt().Time)
				if duration > 0 {
					totalDuration += duration
					count++
				}
				break
			}
		}

		if count >= 20 {
			break // Enough samples
		}
	}

	if count == 0 {
		metric.Status = "No Data"
		metric.Score = 0.5
		metric.Details = "Not enough issue data to calculate response time"
		return metric, nil
	}

	avgDuration := totalDuration / time.Duration(count)
	avgDays := avgDuration.Hours() / 24

	metric.Details = fmt.Sprintf("Average response time: %.1f days (%d issues analyzed)", avgDays, count)

	if avgDays <= 2 {
		metric.Status = "Excellent"
		metric.Score = 1.0
	} else if avgDays <= 7 {
		metric.Status = "Good"
		metric.Score = 0.7
	} else if avgDays <= 14 {
		metric.Status = "Fair"
		metric.Score = 0.4
	} else {
		metric.Status = "Slow"
		metric.Score = 0.0
	}
	return metric, nil
}

// PRReviewResponseTimeChecker calculates average PR review response time
type PRReviewResponseTimeChecker struct{}

// Check implements MetricChecker for PRReviewResponseTimeChecker
func (c *PRReviewResponseTimeChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "PR Review Response Time",
		Description: "Measures average time to first review on pull requests",
		MaxScore:    1.0,
	}

	// Get recent closed pull requests
	opts := &github.PullRequestListOptions{
		State:     "closed",
		Sort:      "updated",
		Direction: "desc",
		ListOptions: github.ListOptions{
			PerPage: 30,
		},
	}
	prs, _, err := client.PullRequests.List(ctx, owner, repo, opts)
	if err != nil {
		return metric, fmt.Errorf("failed to list pull requests: %v", err)
	}

	var totalDuration time.Duration
	count := 0

	for _, pr := range prs {
		// Get PR reviews
		reviews, _, err := client.PullRequests.ListReviews(ctx, owner, repo, pr.GetNumber(), nil)
		if err != nil {
			continue
		}

		// Find first review not by PR author
		for _, review := range reviews {
			if review.User.GetLogin() != pr.User.GetLogin() {
				duration := review.SubmittedAt.Sub(pr.GetCreatedAt().Time)
				if duration > 0 {
					totalDuration += duration
					count++
				}
				break
			}
		}

		// If no review, check for comments
		if count == 0 || len(reviews) == 0 {
			comments, _, err := client.Issues.ListComments(ctx, owner, repo, pr.GetNumber(), nil)
			if err == nil && len(comments) > 0 {
				for _, comment := range comments {
					if comment.User.GetLogin() != pr.User.GetLogin() {
						duration := comment.CreatedAt.Sub(pr.GetCreatedAt().Time)
						if duration > 0 {
							totalDuration += duration
							count++
						}
						break
					}
				}
			}
		}

		if count >= 20 {
			break // Enough samples
		}
	}

	if count == 0 {
		metric.Status = "No Data"
		metric.Score = 0.5
		metric.Details = "Not enough PR data to calculate review response time"
		return metric, nil
	}

	avgDuration := totalDuration / time.Duration(count)
	avgHours := avgDuration.Hours()

	metric.Details = fmt.Sprintf("Average review response time: %.1f hours (%d PRs analyzed)", avgHours, count)

	if avgHours <= 24 {
		metric.Status = "Excellent"
		metric.Score = 1.0
	} else if avgHours <= 48 {
		metric.Status = "Good"
		metric.Score = 0.7
	} else if avgHours <= 168 { // 1 week
		metric.Status = "Fair"
		metric.Score = 0.4
	} else {
		metric.Status = "Slow"
		metric.Score = 0.0
	}
	return metric, nil
}

// SignedCommitsChecker calculates ratio of signed commits
type SignedCommitsChecker struct{}

// Check implements MetricChecker for SignedCommitsChecker
func (c *SignedCommitsChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
	metric := SecurityMetric{
		Name:        "Signed Commits",
		Description: "Calculates percentage of signed commits",
		MaxScore:    1.0,
	}

	// Get repository to find default branch
	repoInfo, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return metric, fmt.Errorf("failed to get repository info: %v", err)
	}

	defaultBranch := repoInfo.GetDefaultBranch()
	if defaultBranch == "" {
		defaultBranch = "main"
	}

	// Get recent commits from default branch
	opts := &github.CommitsListOptions{
		SHA: defaultBranch,
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}
	commits, _, err := client.Repositories.ListCommits(ctx, owner, repo, opts)
	if err != nil {
		return metric, fmt.Errorf("failed to list commits: %v", err)
	}

	if len(commits) == 0 {
		metric.Status = "No Data"
		metric.Score = 0.5
		metric.Details = "No commits found to analyze"
		return metric, nil
	}

	signedCount := 0
	for _, commit := range commits {
		if commit.Commit != nil && commit.Commit.Verification != nil {
			if commit.Commit.Verification.GetVerified() {
				signedCount++
			}
		}
	}

	totalCount := len(commits)
	percentage := float64(signedCount) / float64(totalCount) * 100

	metric.Details = fmt.Sprintf("%.1f%% signed (%d/%d commits)", percentage, signedCount, totalCount)

	if percentage >= 90 {
		metric.Status = "Excellent"
		metric.Score = 1.0
	} else if percentage >= 70 {
		metric.Status = "Good"
		metric.Score = 0.7
	} else if percentage >= 50 {
		metric.Status = "Fair"
		metric.Score = 0.5
	} else if percentage > 0 {
		metric.Status = "Poor"
		metric.Score = 0.3
	} else {
		metric.Status = "None"
		metric.Score = 0.0
	}
	return metric, nil
}

// parseRepo parses owner/repo format
func parseRepo(repoArg string) (owner, repo string, err error) {
	parts := strings.Split(repoArg, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid repository format. Expected: owner/repo")
	}
	return parts[0], parts[1], nil
}

// createGitHubClient creates an authenticated GitHub client
func createGitHubClient(ctx context.Context) *github.Client {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		// Return unauthenticated client
		return github.NewClient(nil)
	}

	// Create OAuth2 token source
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: token},
	)
	tc := oauth2.NewClient(ctx, ts)
	return github.NewClient(tc)
}

// generateReport generates and prints the security report
func generateReport(report SecurityReport) {
	fmt.Printf("\nSecurity Posture Score for %s/%s:\n", report.Owner, report.Repo)
	fmt.Println(strings.Repeat("=", 60))

	for i, metric := range report.Metrics {
		fmt.Printf("%d. %s: %s\n", i+1, metric.Name, metric.Status)
		if metric.Details != "" {
			fmt.Printf("   %s\n", metric.Details)
		}
	}

	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("Total Security Score: %.1f/%d\n", report.TotalScore, int(report.MaxScore))
	fmt.Println(strings.Repeat("=", 60))
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: githubsecurityscore owner/repo")
		fmt.Println("\nExample: githubsecurityscore google/go-github")
		fmt.Println("\nOptional: Set GITHUB_TOKEN environment variable for authentication")
		fmt.Println("\nNote: Many metrics require authentication to access.")
		fmt.Println("      Create a token at: https://github.com/settings/tokens")
		fmt.Println("      Required scopes: repo, security_events (for private repos)")
		os.Exit(1)
	}

	owner, repo, err := parseRepo(os.Args[1])
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	client := createGitHubClient(ctx)

	// Check authentication status
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		fmt.Println("⚠️  Warning: No GITHUB_TOKEN found. Running with limited functionality.")
		fmt.Println("   Many security checks require authentication.")
		fmt.Println()
	} else {
		// Verify token is valid
		user, _, err := client.Users.Get(ctx, "")
		if err != nil {
			fmt.Printf("⚠️  Warning: Failed to authenticate with provided token: %v\n", err)
			fmt.Println()
		} else {
			fmt.Printf("✓ Authenticated as: %s\n\n", user.GetLogin())
		}
	}

	// Initialize report
	report := SecurityReport{
		Owner:       owner,
		Repo:        repo,
		Metrics:     make([]SecurityMetric, 0, 12),
		MaxScore:    12.0,
		GeneratedAt: time.Now(),
	}

	// All metric checkers
	checkers := []MetricChecker{
		&ArchiveStatusChecker{},
		&RecentActivityChecker{},
		&DocumentationQualityChecker{},
		&CIWorkflowChecker{},
		&OpenIssuesRatioChecker{},
		&DependencyVulnerabilityChecker{},
		&GitHubDirectoryChecker{},
		&SecurityPolicyChecker{},
		&BranchProtectionChecker{},
		&IssueResponseTimeChecker{},
		&PRReviewResponseTimeChecker{},
		&SignedCommitsChecker{},
	}

	fmt.Printf("Analyzing security posture for %s/%s...\n\n", owner, repo)

	// Run all checks
	successCount := 0
	errorCount := 0

	for _, checker := range checkers {
		metric, err := checker.Check(ctx, client, owner, repo)
		if err != nil {
			// Log error but continue with other checks
			errorCount++
			if strings.Contains(err.Error(), "401") {
				// Silently skip auth errors - user already warned
			} else if strings.Contains(err.Error(), "404") {
				// Repository or feature not found - add metric with 0 score
				metric.Score = 0.0
				metric.Status = "Not Available"
				report.Metrics = append(report.Metrics, metric)
			} else {
				fmt.Printf("⚠️  Warning: %v\n", err)
			}
			continue
		}
		successCount++
		report.Metrics = append(report.Metrics, metric)
		report.TotalScore += metric.Score
	}

	if len(report.Metrics) == 0 {
		fmt.Println("\n❌ Error: Could not retrieve any metrics. Please check:")
		fmt.Println("   1. Repository exists and is accessible")
		fmt.Println("   2. GITHUB_TOKEN is set and valid")
		fmt.Println("   3. Token has required scopes (repo, security_events)")
		os.Exit(1)
	}

	// Generate and display report
	generateReport(report)

	// Summary
	fmt.Printf("\n📊 Metrics collected: %d/%d\n", successCount, len(checkers))
	if errorCount > 0 {
		fmt.Printf("⚠️  Skipped %d metric(s) due to permissions or availability\n", errorCount)
	}
}
