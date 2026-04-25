package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"redisbigkey/internal/analyzer"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6379", "Redis address")
	password := flag.String("password", "", "Redis password")
	db := flag.Int("db", 0, "Redis database")
	scanCount := flag.Int64("scan-count", 1000, "SCAN COUNT value")
	pipelineSize := flag.Int("pipeline-size", 200, "number of keys per pipeline")
	sleepMS := flag.Int("sleep-ms", 10, "sleep milliseconds after each SCAN batch")
	topN := flag.Int("top", 100, "number of largest keys to keep")
	prefixDepth := flag.Int("prefix-depth", 2, "prefix depth split by ':'")
	csvDir := flag.String("csv-dir", "./reports", "directory for CSV reports")
	flag.Parse()

	config := analyzer.Config{
		Addr:         *addr,
		Password:     *password,
		DB:           *db,
		ScanCount:    *scanCount,
		PipelineSize: *pipelineSize,
		Sleep:        time.Duration(*sleepMS) * time.Millisecond,
		TopN:         *topN,
		PrefixDepth:  *prefixDepth,
	}
	config.OnProgress = func(progress analyzer.Progress) {
		fmt.Fprintf(os.Stderr, "\r%s", analyzer.FormatProgress(progress))
		if progress.Cursor == 0 {
			fmt.Fprintln(os.Stderr)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, config, *csvDir); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, config analyzer.Config, csvDir string) error {
	fmt.Println("Redis Big Key Analyzer")
	fmt.Println("建议：线上环境优先连接只读从库；首次运行可使用 --scan-count 500 --pipeline-size 100 --sleep-ms 20。")
	fmt.Printf("target=%s db=%d scan-count=%d pipeline-size=%d sleep=%s top=%d prefix-depth=%d\n",
		config.Addr, config.DB, config.ScanCount, config.PipelineSize, config.Sleep, config.TopN, config.PrefixDepth)

	redisAnalyzer, err := analyzer.New(config)
	if err != nil {
		return err
	}
	defer redisAnalyzer.Close()

	summary, err := redisAnalyzer.Analyze(ctx)
	if err != nil {
		return err
	}

	fmt.Println()
	summary.Print(os.Stdout, config.TopN)

	if err := analyzer.WriteCSVReports(csvDir, summary); err != nil {
		return err
	}
	fmt.Printf("\nCSV reports written to %s\n", csvDir)
	return nil
}
