## SpeedMon - WiFi Speed Monitor

A CLI tool that automatically monitors your internet speed at regular intervals and logs results to a CSV file. Designed to help you collect evidence of speed drops to share with your ISP.

Results are sorted by **lowest download speed first**, so the worst performance is always visible at the top.

## Installation

```bash
# Build from source (requires Go 1.21+)
go build -o speedmon.exe .
```

## Usage

```bash
# Run with defaults (expected speed: 200 Mbps, interval: 10 minutes)
speedmon

# Set your plan speed and check interval
speedmon --speed 200 --interval 10

# Custom CSV output path
speedmon --speed 200 --interval 5 --output my_results.csv
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--speed` | `200` | Your expected plan speed in Mbps. Tests below this are marked **SLOW**. |
| `--interval` | `10` | Minutes between each speed test. |
| `--output` | `speed_results.csv` | Path for the CSV results file. |

## How It Works

1. Runs a speed test immediately on startup
2. Repeats every `--interval` minutes automatically
3. After each test, displays a full table sorted by lowest download speed
4. Appends every result to a CSV file
5. On Ctrl+C, prints a final summary before exiting

## Output

The table shows all tests sorted worst-first:

```
=============================================================================
  WiFi Speed Monitor | Plan: 200 Mbps | Interval: 10 min
  Started: 2026-02-10 14:30:00 | Tests: 5
=============================================================================
#    | Time                |    Download |      Upload |      Ping |    Jitter | Status
-------------------------------------------------------------------------------------
1    | 2026-02-10 15:20:00 |   45.32 Mbps |  102.1 Mbps |  12.3 ms |   8.1 ms |  SLOW
2    | 2026-02-10 16:00:00 |   98.76 Mbps |  115.4 Mbps |   5.1 ms |   2.3 ms |  SLOW
3    | 2026-02-10 14:40:00 |  195.40 Mbps |  210.8 Mbps |   3.2 ms |   0.5 ms |  SLOW
4    | 2026-02-10 14:30:00 |  215.40 Mbps |  210.8 Mbps |   3.2 ms |   0.5 ms |    OK
5    | 2026-02-10 15:00:00 |  218.10 Mbps |  220.1 Mbps |   2.8 ms |   0.3 ms |    OK
-------------------------------------------------------------------------------------

  SUMMARY
  Avg Download : 154.60 Mbps
  Avg Upload   : 171.84 Mbps
  Min Download : 45.32 Mbps
  Max Download : 218.10 Mbps
  Tests Below  : 3 / 5 (60.0%)
```

## CSV Format

The CSV file (`speed_results.csv`) can be opened in Excel or shared directly with your ISP:

```
Timestamp,Download (Mbps),Upload (Mbps),Latency (ms),Jitter (ms),Server,Status
2026-02-10 09:49:06,215.97,217.29,3.66,0.16,Noida - Tata Play Fiber,OK
```

## Tips

- Run for **2 days** to get comprehensive data: speedmon --speed 200 --interval 10`
- This will collect ~288 data points over 48 hours
- Results persist in the CSV -- if you restart the tool, it loads previous results
- Share the CSV file with your ISP as proof of speed issues
