# PowerShell Cross-Platform Build Script for Markdown-Blog
# Usage: .\build-all.ps1
# Description: Cross-platform compilation script for multi-architecture release

param(
    [string]$Version = "1.0.0",
    [switch]$SkipClean,
    [switch]$OnlyLinux
)

$ErrorActionPreference = "Stop"

Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Markdown-Blog Build Tool" -ForegroundColor Cyan
Write-Host "  Version: $Version" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""

# Project name
$ProjectName = "markdown-blog"

# Create output directory
$OutputDir = "release\v$Version"
if (-not (Test-Path $OutputDir)) {
    New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
    Write-Host "[OK] Created output directory: $OutputDir" -ForegroundColor Green
}

# Clean old files (unless skip is specified)
if (-not $SkipClean) {
    Write-Host "[INFO] Cleaning old build files..." -ForegroundColor Yellow
    Get-ChildItem -Path $OutputDir -File | Remove-Item -Force
}

# Define target platforms
if ($OnlyLinux) {
    $Targets = @(
        @{OS="linux"; ARCH="amd64"; Output="$ProjectName-linux-amd64"; Desc="Linux x64"},
        @{OS="linux"; ARCH="arm64"; Output="$ProjectName-linux-arm64"; Desc="Linux ARM64"}
    )
    Write-Host "[INFO] Building Linux platforms only" -ForegroundColor Yellow
} else {
    $Targets = @(
        @{OS="windows"; ARCH="amd64"; Output="$ProjectName-windows-amd64.exe"; Desc="Windows x64"},
        @{OS="windows"; ARCH="386"; Output="$ProjectName-windows-386.exe"; Desc="Windows x86"},
        @{OS="linux"; ARCH="amd64"; Output="$ProjectName-linux-amd64"; Desc="Linux x64"},
        @{OS="linux"; ARCH="arm64"; Output="$ProjectName-linux-arm64"; Desc="Linux ARM64"},
        @{OS="darwin"; ARCH="amd64"; Output="$ProjectName-macos-amd64"; Desc="macOS Intel"},
        @{OS="darwin"; ARCH="arm64"; Output="$ProjectName-macos-arm64"; Desc="macOS Apple Silicon"}
    )
}

Write-Host ""
Write-Host "[INFO] Starting compilation for $($Targets.Count) platforms..." -ForegroundColor Cyan
Write-Host ""

# Statistics
$SuccessCount = 0
$FailCount = 0
$TotalSize = 0
$Results = @()

# Compile for each target platform
foreach ($Target in $Targets) {
    Write-Host "----------------------------------------" -ForegroundColor DarkGray
    Write-Host "[BUILD] $($Target.Desc) ($($Target.OS)/$($Target.ARCH))" -ForegroundColor Cyan
    
    $env:GOOS = $Target.OS
    $env:GOARCH = $Target.ARCH
    $env:CGO_ENABLED = "0"
    $OutputPath = Join-Path $OutputDir $Target.Output
    
    $StartTime = Get-Date
    
    try {
        # Execute compilation with ldflags optimization
        $LdFlags = "-s -w -X main.Version=$Version"
        go build -ldflags "$LdFlags" -trimpath -o $OutputPath
        
        if ($LASTEXITCODE -eq 0) {
            $EndTime = Get-Date
            $Duration = ($EndTime - $StartTime).TotalSeconds
            $FileSize = (Get-Item $OutputPath).Length
            $FileSizeMB = $FileSize / 1MB
            $TotalSize += $FileSize
            
            Write-Host "  [SUCCESS]" -ForegroundColor Green
            Write-Host "     Size: $([math]::Round($FileSizeMB, 2)) MB" -ForegroundColor Gray
            Write-Host "     Time: $([math]::Round($Duration, 2)) seconds" -ForegroundColor Gray
            
            $SuccessCount++
            $Results += @{
                Target = $Target.Desc
                File = $Target.Output
                Size = $FileSizeMB
                Time = $Duration
            }
        } else {
            Write-Host "  [FAILED]" -ForegroundColor Red
            $FailCount++
        }
    } catch {
        Write-Host "  [ERROR]: $($_.Exception.Message)" -ForegroundColor Red
        $FailCount++
    } finally {
        Write-Host ""
    }
}

# Clear environment variables
Remove-Item env:GOOS -ErrorAction SilentlyContinue
Remove-Item env:GOARCH -ErrorAction SilentlyContinue
Remove-Item env:CGO_ENABLED -ErrorAction SilentlyContinue

# Display compilation summary
Write-Host "========================================" -ForegroundColor Cyan
Write-Host "  Build Summary" -ForegroundColor Cyan
Write-Host "========================================" -ForegroundColor Cyan
Write-Host ""
Write-Host "[SUCCESS] Count: $SuccessCount" -ForegroundColor Green
Write-Host "[FAILED] Count: $FailCount" -ForegroundColor $(if ($FailCount -gt 0) { "Red" } else { "Green" })
Write-Host "[TOTAL] Size: $([math]::Round($TotalSize / 1MB, 2)) MB" -ForegroundColor Yellow
Write-Host ""

if ($Results.Count -gt 0) {
    Write-Host "Detailed Results:" -ForegroundColor Cyan
    Write-Host ""
    
    $TableData = $Results | ForEach-Object {
        [PSCustomObject]@{
            Platform = $_.Target
            Filename = $_.File
            SizeMB = [math]::Round($_.Size, 2)
            DurationSec = [math]::Round($_.Time, 2)
        }
    }
    
    $TableData | Format-Table -AutoSize
}

Write-Host "Output Directory: $OutputDir" -ForegroundColor Yellow
Write-Host ""

# Generate README file
$ReadmePath = Join-Path $OutputDir "README.txt"
$ReadmeContent = @"
Markdown-Blog v$Version Release Package
========================================

Build Time: $(Get-Date -Format "yyyy-MM-dd HH:mm:ss")

Available Versions:
"@

foreach ($Result in $Results) {
    $ReadmeContent += "`n- $($Result.Target): $($Result.File) ($([math]::Round($Result.Size, 2)) MB)"
}

$ReadmeContent += @"


Usage Instructions:
-------------------
1. Download the executable file for your platform
2. Run: ./$(if ($Results[0].File -like "*.exe") { $Results[0].File } else { $Results[0].File })
3. Access: http://localhost:8080

Configuration: config.yaml
Articles Directory: md/
Data Directory: data/

For more information, visit: https://gitee.com/ujq/markdown-blog
"@

Set-Content -Path $ReadmePath -Value $ReadmeContent -Encoding UTF8
Write-Host "[INFO] Generated README file: $ReadmePath" -ForegroundColor Green

Write-Host ""
Write-Host "[COMPLETE] All operations finished!" -ForegroundColor Green
Write-Host ""

# If there are failed compilations, exit code is 1
if ($FailCount -gt 0) {
    exit 1
}
