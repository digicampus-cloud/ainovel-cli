package quality

import (
	"math"
	"strings"
	"unicode"
)

// 本文件从 super-novel-writer skill 的 scripts/metrics_gate.py（v2.10 P1）移植。
//
// 从「词表去 AI」升级到「统计去 AI」：quality.go 的节奏检测是段落级 CV（黑名单思路），
// 本文件补句级统计学维度——治句长均匀、词汇贫乏、句式复读这类 AI 特征：
//
//	TTR        词汇丰富度（type-token ratio）
//	Sigma2     句长方差
//	BurstCV    句长突变系数（std/mean）
//	TrigramUniq / TrigramRep  三元组去重率 / 重复率
//
// 设计契约（与 quality.go 一致）：仅返事实，不阻断；是否阻断由调用方裁定。
//
// ⚠️ ponytail: 分词用单字切分（零依赖，对齐 README「零外部依赖」）。中文单字 TTR
// 自然文本约 0.5-0.7，量纲高于 jieba 分词口径，故 TTR 阈值按单字口径重标定（见
// ttrReview/ttrBlock）；σ²/BurstCV/trigram 不依赖分词，阈值与 Python 一致。
// 阈值为起点值，正式启用前须按 110 个过审样本回归校准（BLOCK 线设在样本上限之上）。

// 量化指标阈值（起点值，待样本回归校准）。
const (
	Sigma2Min     = 8.0  // 句长方差下限
	BurstCVMin    = 0.40 // 句长突变系数下限
	TrigramUniqMin = 0.85 // 三元组去重率下限
	TrigramRepMax  = 0.08 // 三元组重复率上限（超标→可 ack 的 REVIEW）
	// 单字口径 TTR：自然文本 ≈0.5-0.7，复读文本 <0.2。
	// 阈值远低于 Python 的 0.40（那是 jieba 分词口径）。
	ttrBlockSingleChar = 0.20
	ttrReviewSingleChar = 0.35
	minTokens          = 50 // 低于此 token 数不做 TTR/trigram 硬判（数据不足）
	minSentences       = 5  // 低于此句数不做 σ²/BurstCV 硬判
)

// Metrics 是量化人写指标结果（仅事实）。
type Metrics struct {
	TTR          float64 `json:"ttr"`
	Sigma2       float64 `json:"sigma2"`
	BurstCV      float64 `json:"burst_cv"`
	TrigramUniq  float64 `json:"trigram_uniq"`
	TrigramRep   float64 `json:"trigram_rep"`
	TokenCount   int     `json:"token_count"`
	SentenceCount int    `json:"sentence_count"`
}

// MetricReview 是一条可被 --ack 放行的软告警。
type MetricReview struct {
	Msg  string   `json:"msg"`
	Keys []string `json:"keys"`
}

// MetricsResult 是 CountMetrics 的完整产出。
type MetricsResult struct {
	Metrics
	Block   []string       `json:"block,omitempty"`
	Review  []MetricReview `json:"review,omitempty"`
	Advisory []string      `json:"advisory,omitempty"`
	// Short 表示文本过短，统计仅供参考（调用方不应据此 BLOCK）。
	Short bool `json:"short"`
}

// Tokenize 把文本切成 token：零依赖单字切分，剔标点与空白。
// 返回 []string（每个元素是一个中文字符 / 连续拉丁词 / 数字串）。
func Tokenize(text string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			out = append(out, string(r))
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// SentenceLengths 按句末标点（。！？!?）分句，返回每句「有效字符数」
// （剔标点空白，只计中/英/数字）。
func SentenceLengths(text string) []int {
	var lens []int
	cur := 0
	for _, r := range text {
		if r == '。' || r == '！' || r == '？' || r == '!' || r == '?' {
			if cur > 0 {
				lens = append(lens, cur)
			}
			cur = 0
			continue
		}
		if isContentRune(r) {
			cur++
		}
	}
	if cur > 0 {
		lens = append(lens, cur)
	}
	return lens
}

func isContentRune(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// TTR 词汇丰富度 = 去重 token 数 / 总 token 数；空返回 0。
func TTR(tokens []string) float64 {
	if len(tokens) == 0 {
		return 0
	}
	set := make(map[string]struct{}, len(tokens))
	for _, t := range tokens {
		set[t] = struct{}{}
	}
	return float64(len(set)) / float64(len(tokens))
}

// Sigma2 句长方差（总体方差）；<2 句返回 0。
func Sigma2(lengths []int) float64 {
	if len(lengths) < 2 {
		return 0
	}
	mean := 0.0
	for _, l := range lengths {
		mean += float64(l)
	}
	mean /= float64(len(lengths))
	var sum float64
	for _, l := range lengths {
		d := float64(l) - mean
		sum += d * d
	}
	return sum / float64(len(lengths))
}

// BurstCV 句长突变系数 = std/mean；<2 句或 mean<=0 返回 0。
func BurstCV(lengths []int) float64 {
	if len(lengths) < 2 {
		return 0
	}
	mean := 0.0
	for _, l := range lengths {
		mean += float64(l)
	}
	mean /= float64(len(lengths))
	if mean <= 0 {
		return 0
	}
	variance := Sigma2(lengths)
	return math.Sqrt(variance) / mean
}

// TrigramStats 返回 (重复率, 去重率)。token<3 返回 (0,1)。
func TrigramStats(tokens []string) (rep, uniq float64) {
	if len(tokens) < 3 {
		return 0, 1
	}
	total := len(tokens) - 2
	set := make(map[string]struct{}, total)
	for i := 0; i < total; i++ {
		set[strings.Join(tokens[i:i+3], "\x00")] = struct{}{}
	}
	u := float64(len(set)) / float64(total)
	return 1 - u, u
}

// CountMetrics 综合判定，产出事实 + 分级线索（Block/Review/Advisory）。
func CountMetrics(text string) MetricsResult {
	tokens := Tokenize(text)
	lens := SentenceLengths(text)
	rep, uniq := TrigramStats(tokens)
	r := MetricsResult{
		Metrics: Metrics{
			TTR:           round4(TTR(tokens)),
			Sigma2:        round4(Sigma2(lens)),
			BurstCV:       round4(BurstCV(lens)),
			TrigramUniq:   round4(uniq),
			TrigramRep:    round4(rep),
			TokenCount:    len(tokens),
			SentenceCount: len(lens),
		},
	}
	r.Short = len(lens) < minSentences || len(tokens) < minTokens
	if r.Short {
		r.Advisory = append(r.Advisory,
			"文本过短，统计指标仅供参考，不作硬判")
		return r
	}

	// σ² 硬伤（统计硬伤，不可 ack）
	if r.Sigma2 < Sigma2Min {
		r.Block = append(r.Block,
			"句长方差 σ² 过低 → 句式过于均匀，需长短句交替")
	}
	// BurstCV 硬伤
	if r.BurstCV < BurstCVMin {
		r.Block = append(r.Block,
			"句长突变 BurstCV 过低 → 节奏单调，需短句+长句错落")
	}
	// TTR（单字口径阈值）
	if r.TTR < ttrBlockSingleChar {
		r.Block = append(r.Block,
			"词汇丰富度 TTR 过低 → 词汇贫乏/复读，换具象名物与动作词")
	} else if r.TTR < ttrReviewSingleChar {
		r.Review = append(r.Review, MetricReview{
			Msg:  "词汇丰富度 TTR 偏低 → 建议换具象名物与动作词",
			Keys: []string{"ttr"},
		})
	}
	// trigram 去重率硬伤
	if r.TrigramUniq < TrigramUniqMin {
		r.Block = append(r.Block, "三元组去重率过低 → 句式复读")
	}
	// trigram 重复率 → REVIEW（可 ack）
	if r.TrigramRep > TrigramRepMax {
		r.Review = append(r.Review, MetricReview{
			Msg:  "三元组重复率过高 → 高频句式，建议换写法",
			Keys: []string{"trigram_rep"},
		})
	}
	return r
}

// AckReleases 判定 --ack 是否放行所有 REVIEW 项（纯函数）。
// 放行条件：没有未被 ack key 覆盖的 review 项。Block 与此无关（恒阻断）。
func AckReleases(review []MetricReview, ack map[string]bool) bool {
	for _, rv := range review {
		covered := false
		for _, k := range rv.Keys {
			if ack[k] {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func round4(f float64) float64 { return math.Round(f*10000) / 10000 }
