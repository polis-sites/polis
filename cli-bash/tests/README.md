# polis CLI Test Suite

Automated tests for the bash polis CLI. Run them from any directory: each test creates a
`test-data/` directory there, works inside it, and removes it. Git is not needed, and the suite
never commits or pushes anything.

## Quick Start

```bash
# Run all tests
./tests/run_tests.sh

# Skip network API calls
./tests/run_tests.sh --skip-network

# Run specific category
./tests/run_tests.sh --category unit

# Cleanup orphaned test data (from failed tests)
./tests/run_tests.sh --cleanup

# JSON output for automation
./tests/run_tests.sh --json
```

A full run reports 0 failures and 0 skips. Without python3, the tests that need a stand-in
discovery service skip.

## How It Works

**Test lifecycle:**
1. `setup_test_env()` creates a fresh `test-data/` in the directory you ran from and enters it
2. The test runs polis commands there (`polis init` writes the usual site layout:
   `content/pub.polis.core/`, `.well-known/polis`, `.polis/`)
3. `teardown_test_env()` returns to the starting directory and deletes `test-data/`

If you run the suite inside a git repository, teardown also unstages anything a test staged
under `test-data/`; outside one, that step is skipped.

## Test Categories

### Unit Tests (`--category unit`)
Each command in isolation, one file per area (`unit/test_*.sh`): init, post, republish,
unpublish, rebuild, clone, tag, rotate-key, register and unregister, signing base, comment
verification, JSON errors, version, and the upgrade script's verification.

### Integration Tests (`--category integration`)
Command sequences:
- `test_post_workflow.sh` - Full init → post → republish cycle

### E2E Tests (`--category e2e`)
Whole workflows between two sites, with no network:
- `test_blessing_workflow.sh` - One site comments on another's post, and the post's author sees
  the request and grants or denies it. The discovery service is a python3 stand-in that checks
  signatures and who may see a request, as the real one does

## Options

| Option | Description |
|--------|-------------|
| `--json` | Output results in JSON format |
| `--category TYPE` | Run only tests of TYPE (unit, integration, e2e, all) |
| `--skip-network` | Skip actual API calls, assume success |
| `--cleanup` | Cleanup orphaned test data (from failed tests) |
| `--help` | Show help message |

## Directory Structure

```
tests/
├── run_tests.sh              # Main test runner
├── lib/
│   ├── test_framework.sh     # Core utilities (setup/teardown)
│   ├── assertions.sh         # JSON/file assertions
│   └── fixtures.sh           # Test data generators
├── unit/                     # Unit tests
├── integration/              # Integration tests
└── e2e/                      # End-to-end tests
```

## Writing New Tests

1. Create a test file in the appropriate directory (unit/, integration/, e2e/)
2. Define test functions using the framework pattern
3. Call `run_test` for each test

⚠️ Test files are sourced into one shell, so an environment variable one file sets is visible
to the next. A test that bails out early must call `mark_skip`, or it counts as a pass.

Example:

```bash
#!/bin/bash
# test_my_feature.sh

test_my_feature() {
    setup_test_env "my_feature"
    trap teardown_test_env EXIT

    # Initialize polis
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    # Create a test post
    local post_path
    post_path=$(create_sample_post "my-post.md" "Test Post")

    # Run command
    local result
    result=$("$POLIS_BIN" --json post "$post_path" 2>&1)

    # Assertions
    assert_exit_code 0 $? || return 1
    assert_json_success "$result" "post" || return 1

    return 0
}

run_test "My Feature" test_my_feature
```

## Recovering from Failed Tests

If a test fails or is interrupted:

```bash
# Clean up orphaned test-data/
./tests/run_tests.sh --cleanup

# Or manually
rm -rf test-data/
```

The framework also auto-cleans orphaned `test-data/` at the start of each run.
