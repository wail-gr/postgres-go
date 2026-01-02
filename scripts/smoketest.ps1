# PayMora Smoke Test Script
# Runs inline performance tests without external dependencies

param(
    [string]$Url = "http://localhost:8080",
    [int]$Duration = 30,
    [int]$Concurrency = 50,
    [int]$Warmup = 5
)

Write-Host ""
Write-Host "===============================================================" -ForegroundColor Cyan
Write-Host "           PayMora Performance Smoke Test                      " -ForegroundColor Cyan
Write-Host "===============================================================" -ForegroundColor Cyan
Write-Host ""

# Test configuration
$endpoints = @(
    @{ Name = "health"; Path = "/health"; Method = "GET" },
    @{ Name = "ready"; Path = "/ready"; Method = "GET" }
)

# Metrics storage
$script:totalRequests = 0
$script:successRequests = 0
$script:failedRequests = 0
$script:latencies = [System.Collections.ArrayList]::new()
$script:lock = [System.Threading.SpinLock]::new($false)

function Test-Endpoint {
    param($BaseUrl, $Path)
    
    try {
        $sw = [System.Diagnostics.Stopwatch]::StartNew()
        $response = Invoke-WebRequest -Uri "$BaseUrl$Path" -Method GET -TimeoutSec 10 -UseBasicParsing -ErrorAction SilentlyContinue
        $sw.Stop()
        
        $latencyMs = $sw.Elapsed.TotalMilliseconds
        
        return @{
            Success = ($response.StatusCode -ge 200 -and $response.StatusCode -lt 300)
            LatencyMs = $latencyMs
            StatusCode = $response.StatusCode
        }
    }
    catch {
        return @{
            Success = $false
            LatencyMs = 0
            StatusCode = 0
        }
    }
}

function Run-LoadTest {
    param(
        [string]$BaseUrl,
        [int]$DurationSec,
        [int]$Workers
    )
    
    $startTime = Get-Date
    $endTime = $startTime.AddSeconds($DurationSec)
    
    Write-Host "Starting load test..." -ForegroundColor Yellow
    Write-Host "  URL: $BaseUrl"
    Write-Host "  Duration: ${DurationSec}s"
    Write-Host "  Workers: $Workers"
    Write-Host ""
    
    # Run workers in parallel using runspaces
    $runspacePool = [runspacefactory]::CreateRunspacePool(1, $Workers)
    $runspacePool.Open()
    
    $jobs = @()
    $results = [System.Collections.Concurrent.ConcurrentBag[object]]::new()
    
    $scriptBlock = {
        param($BaseUrl, $EndTime, $Endpoints)
        
        $localResults = @{
            Total = 0
            Success = 0
            Failed = 0
            Latencies = [System.Collections.ArrayList]::new()
        }
        
        while ((Get-Date) -lt $EndTime) {
            foreach ($ep in $Endpoints) {
                try {
                    $sw = [System.Diagnostics.Stopwatch]::StartNew()
                    $response = Invoke-WebRequest -Uri "$BaseUrl$($ep.Path)" -Method GET -TimeoutSec 5 -UseBasicParsing -ErrorAction SilentlyContinue
                    $sw.Stop()
                    
                    $localResults.Total++
                    if ($response.StatusCode -ge 200 -and $response.StatusCode -lt 300) {
                        $localResults.Success++
                    } else {
                        $localResults.Failed++
                    }
                    [void]$localResults.Latencies.Add($sw.Elapsed.TotalMilliseconds)
                }
                catch {
                    $localResults.Total++
                    $localResults.Failed++
                }
            }
        }
        
        return $localResults
    }
    
    # Start workers
    for ($i = 0; $i -lt $Workers; $i++) {
        $runspace = [powershell]::Create()
        $runspace.RunspacePool = $runspacePool
        [void]$runspace.AddScript($scriptBlock)
        [void]$runspace.AddArgument($BaseUrl)
        [void]$runspace.AddArgument($endTime)
        [void]$runspace.AddArgument($endpoints)
        
        $jobs += @{
            Runspace = $runspace
            Handle = $runspace.BeginInvoke()
        }
    }
    
    # Progress indicator
    $elapsed = 0
    while ($elapsed -lt $DurationSec) {
        Start-Sleep -Seconds 1
        $elapsed++
        $pct = [math]::Round(($elapsed / $DurationSec) * 100)
        Write-Progress -Activity "Running Load Test" -Status "$pct% complete" -PercentComplete $pct
    }
    Write-Progress -Activity "Running Load Test" -Completed
    
    # Collect results
    $allLatencies = [System.Collections.ArrayList]::new()
    $totalReqs = 0
    $successReqs = 0
    $failedReqs = 0
    
    foreach ($job in $jobs) {
        $result = $job.Runspace.EndInvoke($job.Handle)
        if ($result) {
            $totalReqs += $result.Total
            $successReqs += $result.Success
            $failedReqs += $result.Failed
            $allLatencies.AddRange($result.Latencies)
        }
        $job.Runspace.Dispose()
    }
    
    $runspacePool.Close()
    $runspacePool.Dispose()
    
    $actualDuration = ((Get-Date) - $startTime).TotalSeconds
    
    return @{
        TotalRequests = $totalReqs
        SuccessRequests = $successReqs
        FailedRequests = $failedReqs
        Latencies = $allLatencies
        DurationSec = $actualDuration
    }
}

function Calculate-Stats {
    param($Results)
    
    $latencies = $Results.Latencies | Sort-Object
    
    if ($latencies.Count -eq 0) {
        return @{
            RPS = 0
            AvgLatency = 0
            MinLatency = 0
            MaxLatency = 0
            P50 = 0
            P90 = 0
            P95 = 0
            P99 = 0
        }
    }
    
    $sum = ($latencies | Measure-Object -Sum).Sum
    $count = $latencies.Count
    
    return @{
        RPS = [math]::Round($Results.TotalRequests / $Results.DurationSec, 2)
        AvgLatency = [math]::Round($sum / $count, 3)
        MinLatency = [math]::Round($latencies[0], 3)
        MaxLatency = [math]::Round($latencies[-1], 3)
        P50 = [math]::Round($latencies[[math]::Floor($count * 0.50)], 3)
        P90 = [math]::Round($latencies[[math]::Floor($count * 0.90)], 3)
        P95 = [math]::Round($latencies[[math]::Floor($count * 0.95)], 3)
        P99 = [math]::Round($latencies[[math]::Min([math]::Floor($count * 0.99), $count - 1)], 3)
    }
}

function Print-Report {
    param($Results, $Stats)
    
    Write-Host ""
    Write-Host "===============================================================" -ForegroundColor Cyan
    Write-Host "                   PERFORMANCE TEST REPORT                     " -ForegroundColor Cyan
    Write-Host "===============================================================" -ForegroundColor Cyan
    Write-Host ""
    
    Write-Host "SUMMARY" -ForegroundColor Yellow
    Write-Host "---------------------------------------------------------------"
    Write-Host "  Test Duration:     $([math]::Round($Results.DurationSec, 2))s"
    Write-Host "  Total Requests:    $($Results.TotalRequests)"
    $successRate = if ($Results.TotalRequests -gt 0) { [math]::Round(($Results.SuccessRequests / $Results.TotalRequests) * 100, 2) } else { 0 }
    Write-Host "  Successful:        $($Results.SuccessRequests) ($successRate%)"
    Write-Host "  Failed:            $($Results.FailedRequests)"
    Write-Host ""
    
    Write-Host "THROUGHPUT" -ForegroundColor Yellow
    Write-Host "---------------------------------------------------------------"
    Write-Host "  Requests/Second:   $($Stats.RPS) RPS"
    Write-Host ""
    
    Write-Host "LATENCY" -ForegroundColor Yellow
    Write-Host "---------------------------------------------------------------"
    Write-Host "  Average:           $($Stats.AvgLatency) ms"
    Write-Host "  Min:               $($Stats.MinLatency) ms"
    Write-Host "  Max:               $($Stats.MaxLatency) ms"
    Write-Host ""
    Write-Host "  Percentiles:"
    Write-Host "    P50:             $($Stats.P50) ms"
    Write-Host "    P90:             $($Stats.P90) ms"
    Write-Host "    P95:             $($Stats.P95) ms"
    Write-Host "    P99:             $($Stats.P99) ms"
    Write-Host ""
    
    # Target check
    $target = 3.0
    if ($Stats.P99 -le $target) {
        Write-Host "  [PASS] P99 meets target (<= ${target}ms)" -ForegroundColor Green
    } else {
        Write-Host "  [WARN] P99 exceeds target (> ${target}ms)" -ForegroundColor Yellow
    }
    Write-Host ""
    
    # Memory usage
    $process = Get-Process -Id $PID
    $memMB = [math]::Round($process.WorkingSet64 / 1MB, 2)
    Write-Host "RESOURCE USAGE" -ForegroundColor Yellow
    Write-Host "---------------------------------------------------------------"
    Write-Host "  Memory (test client): $memMB MB"
    Write-Host ""
    
    Write-Host "===============================================================" -ForegroundColor Cyan
    if ($successRate -ge 99 -and $Stats.P99 -le 3.0) {
        Write-Host "  VERDICT: PASSED - Meets performance targets" -ForegroundColor Green
    } else {
        Write-Host "  VERDICT: NEEDS REVIEW - Check metrics above" -ForegroundColor Yellow
    }
    Write-Host "===============================================================" -ForegroundColor Cyan
}

# Main execution
Write-Host "Checking server availability at $Url..."
try {
    $check = Invoke-WebRequest -Uri "$Url/health" -Method GET -TimeoutSec 5 -UseBasicParsing -ErrorAction Stop
    Write-Host "Server is running!" -ForegroundColor Green
}
catch {
    Write-Host "Server not available at $Url" -ForegroundColor Red
    Write-Host "Please start the test server first:" -ForegroundColor Yellow
    Write-Host "  go run cmd/testserver/main.go" -ForegroundColor White
    exit 1
}

# Warmup
if ($Warmup -gt 0) {
    Write-Host ""
    Write-Host "Warming up for ${Warmup}s..." -ForegroundColor Yellow
    $null = Run-LoadTest -BaseUrl $Url -DurationSec $Warmup -Workers ([math]::Max(1, $Concurrency / 2))
}

# Main test
Write-Host ""
Write-Host "Running main test phase..." -ForegroundColor Yellow
$results = Run-LoadTest -BaseUrl $Url -DurationSec $Duration -Workers $Concurrency

# Calculate stats and print report
$stats = Calculate-Stats -Results $results
Print-Report -Results $results -Stats $stats
