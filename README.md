# Terraform Drift Detector

A lightweight, real-time Terraform state drift detection utility featuring both an **interactive Web UI Dashboard** and a **one-time CLI scanner**. It helps identify discrepancy statuses between your infrastructure recorded in your state files (local or AWS S3) and actual cloud environments.

---

## How It Works

The Terraform Drift Detector analyzes your infrastructure state and maps it directly to your cloud provider. It runs in the following phases:

1. **State Loading**: Parses the specified Terraform state file (`.tfstate`). It can read from a local file path or stream directly from an AWS S3 bucket URI (e.g. `s3://bucket/key`).
2. **Infrastructure Discovery**: Queries your cloud environment using the configured provider:
   - **Mock Provider**: Reads expected live infrastructure resources from a mock JSON configuration file (`mock_cloud.json`) for local development.
   - **AWS Provider**: Makes live AWS SDK queries to describe actual resource status and configurations.
3. **Drift Analysis**: Compares each managed resource's state attributes against its actual cloud configuration:
   - **In Sync**: State attributes match live cloud configurations.
   - **Drifted**: Specific attributes have different values (produces details of expected vs. actual values).
   - **Deleted**: The resource is present in the state file but no longer exists in the cloud.
   - **Unmanaged**: A resource of a tracked type exists in your cloud environment but is not recorded in the Terraform state.
4. **Reporting**: Outputs the differences in console (Text or JSON) or renders them live on a dashboard served over HTTP.

---

## Features

- **Embedded Web UI**: An interactive dashboard showing real-time statistics (in-sync rate, status counters) and structured, searchable lists of resources with diff toggles.
- **S3 State Streaming**: Seamlessly load state files from remote S3 buckets. Supports region parameter overrides directly inside S3 URIs (e.g., `s3://bucket/key?region=us-east-1`).
- **Flexible Providers**: Toggle between a mock provider for zero-cost testing and the live AWS provider for real-world scans.
- **Background Scan Runner**: Click "Run Scan" on the Web UI to trigger a fresh scan asynchronously. Keep up to 50 historical reports in memory.

---

## Installation & Building from Source

Since executable binaries are not tracked in the GitHub repository, you must compile the utility from the Go source code.

### Prerequisites
- **Go SDK**: Make sure Go (version 1.20 or newer) is installed on your machine. You can download it from [golang.org/dl](https://golang.org/dl/).

### Build Instructions

1. **Clone the repository**:
   ```bash
   git clone https://github.com/YOUR_GITHUB_USERNAME/terraform-drift-detector.git
   cd terraform-drift-detector
   ```

2. **Compile the binary**:
   * **On Windows (PowerShell/CMD)**:
     ```powershell
     go build -o drift-detector.exe ./cmd/drift-detector
     ```
   * **On Linux / macOS**:
     ```bash
     go build -o drift-detector ./cmd/drift-detector
     ```

This creates the `drift-detector.exe` (or `drift-detector`) executable in the project root directory.

---

## Usage Commands (Dummy Examples)

Below are generic examples demonstrating how to use the CLI tool or boot up the dashboard.

### 1. One-Time Console CLI Scans

Run a quick audit of your resources directly to the terminal.

* **Using the precompiled executable**:
  ```powershell
  # Perform a scan using a local state file and the mock cloud provider
  .\drift-detector.exe scan -state "local.tfstate" -provider mock -mock-cloud "mock_infra.json"

  # Perform a live AWS scan for resources in a specific region, returning JSON output
  .\drift-detector.exe scan -state "local.tfstate" -provider aws -region "us-west-2" -format json

  # Perform a scan reading state from a remote S3 bucket, checking resources in another region
  .\drift-detector.exe scan -state "s3://company-tf-states/staging/terraform.tfstate?region=us-east-1" -provider aws -region "eu-central-1"
  ```

* **Running via Go source code directly**:
  ```powershell
  go run cmd/drift-detector/main.go scan -state "local.tfstate" -provider aws -region "us-west-2"
  ```

### 2. Booting the Dashboard Web Server

Start the daemon to host the HTTP server and view reports inside your web browser.

* **Using the precompiled executable**:
  ```powershell
  # Start the dashboard server on default port 8080
  .\drift-detector.exe serve -state "s3://company-tf-states/prod/terraform.tfstate?region=us-east-1" -provider aws -region "us-east-1"

  # Run the dashboard on a custom port
  .\drift-detector.exe serve -state "local.tfstate" -provider mock -port 9000
  ```

* **Running via Go source code directly**:
  ```powershell
  go run cmd/drift-detector/main.go serve -state "s3://company-tf-states/prod/terraform.tfstate?region=us-east-1" -provider aws -region "us-east-1" -port 8080
  ```

Once the server is running, navigate to:
👉 `http://localhost:<port>` (e.g., [http://localhost:8080](http://localhost:8080))

---

## Limitations

- **Supported Resource Types**: Currently, the real AWS cloud provider code only fetches and compares **S3 Buckets** (`aws_s3_bucket`) and **EC2 Instances** (`aws_instance`). Other resource types present in your state file will be skipped during live AWS checks.
- **Read-Only Utility**: The tool identifies drifts but **cannot reconcile them**. It does not auto-recreate deleted resources or update your Terraform code files.
- **Ephemeral Scan History**: The server maintains a history of scans in-memory (limited to the last 50 scans). Restarting the web server clears all historical records.
- **Single State Target**: The daemon runs queries against a single targeted state file per execution. To check multiple state files, you must restart the CLI/Server targeting the desired URI.
- **No Authentication for Web Dashboard**: The embedded server does not include built-in user login or access control. It is designed to run locally or behind a secure network tunnel.
