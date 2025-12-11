# Contributing to GitHub Security Score

Thank you for your interest in contributing! This document provides guidelines for contributing to this project.

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR_USERNAME/gh-security-score.git`
3. Create a feature branch: `git checkout -b feature/your-feature-name`
4. Make your changes
5. Test your changes
6. Commit with clear messages
7. Push to your fork
8. Open a Pull Request

## Development Setup

### Prerequisites

- Go 1.21 or higher
- Git
- A GitHub account and personal access token for testing
- Make (optional, but recommended)

### Building

```bash
# Download dependencies
make deps

# Build the application
make build

# Run tests
make test

# Format code
make fmt

# Lint code (requires golangci-lint)
make lint

# Run with example
make run
```

## Code Style

- Follow standard Go conventions
- Run `go fmt` before committing
- Use meaningful variable and function names
- Add comments for exported functions and complex logic
- Keep functions focused and concise

## Adding New Metrics

The tool currently evaluates 12 security and health metrics. To add a new metric:

1. Create a new checker struct that implements the `MetricChecker` interface
2. Implement the `Check` method
3. Add the checker to the `checkers` slice in `main()`
4. Update the max score in the `SecurityReport` initialization
5. Update documentation in README.md
6. Add tests for your new metric

Example:

```go
type NewMetricChecker struct{}

func (c *NewMetricChecker) Check(ctx context.Context, client *github.Client, owner, repo string) (SecurityMetric, error) {
    metric := SecurityMetric{
        Name:        "New Metric",
        Description: "Description of what this checks",
        MaxScore:    1.0,
    }
    
    // Your implementation here
    // Query GitHub API using the client
    // Calculate score based on your criteria
    // Set metric.Status, metric.Score, and metric.Details
    
    return metric, nil
}
```

Then add it to the checkers list in main.go:
```go
checkers := []MetricChecker{
    &ArchiveStatusChecker{},
    &RecentActivityChecker{},
    // ... other checkers ...
    &NewMetricChecker{},  // Add your new checker
}
```

## Testing

- Write tests for new functionality
- Ensure all tests pass before submitting PR
- Test with both authenticated and unauthenticated scenarios
- Test with public and private repositories when possible

## Pull Request Guidelines

- Keep PRs focused on a single feature or fix
- Include tests for new functionality
- Update documentation as needed
- Reference related issues
- Ensure CI checks pass

### PR Title Format

- `feat: Add new feature`
- `fix: Fix bug description`
- `docs: Update documentation`
- `refactor: Code refactoring`
- `test: Add or update tests`
- `chore: Maintenance tasks`

## Reporting Issues

When reporting issues, please include:

- Clear description of the problem
- Steps to reproduce
- Expected vs actual behavior
- Go version and OS
- Example repository (if applicable)
- Error messages or logs

## Code of Conduct

- Be respectful and inclusive
- Welcome newcomers
- Focus on constructive feedback
- Assume good intentions

## Questions?

Feel free to open an issue for questions or discussions about potential contributions.

## License

By contributing, you agree that your contributions will be licensed under the same license as the project (MIT License).
