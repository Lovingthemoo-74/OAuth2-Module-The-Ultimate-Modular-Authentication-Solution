# Contributing to OAuth2 Module

Thank you for your interest in contributing to the OAuth2 Module! This document provides guidelines for contributions.

## Code of Conduct

By participating in this project, you agree to maintain a professional and respectful environment.

## How to Contribute

### 1. Fork and Clone
1. Fork the repository
2. Clone your fork:
```bash
git clone https://github.com/your-username/oauth2-module.git
```

### 2. Set Up Development Environment
1. Install dependencies:
```bash
./scripts/setup.sh  # Unix
./scripts/setup.ps1 # Windows
```

2. Copy configuration:
```bash
cp config.example.yaml config.yaml
```

### 3. Make Changes
1. Create a feature branch:
```bash
git checkout -b feature/your-feature-name
```

2. Make your changes
3. Run tests:
```bash
./scripts/run-all-tests.sh
```

### 4. Submit Changes
1. Push to your fork
2. Create a Pull Request

## Development Guidelines

### Code Style
- Follow Go style guidelines
- Use gofmt for formatting
- Add comments for exported functions
- Update documentation

### Testing
- Add unit tests
- Include integration tests
- Update test documentation
- Maintain test coverage

### Documentation
- Update relevant documentation
- Add code examples
- Include API changes
- Update CHANGELOG.md

## Pull Request Process

1. Update documentation
2. Run all tests
3. Update CHANGELOG.md
4. Submit PR with description

## Contact

For significant changes, please discuss with maintainers first:
- Email: [info@moocodesolutions.com](mailto:info@moocodesolutions.com)
- Website: [https://moocodesolutions.co.uk/](https://moocodesolutions.co.uk/)

## License

By contributing, you agree that your contributions will be licensed under the MIT License.

---
Maintained by [MooCode Solutions](https://moocodesolutions.co.uk/)