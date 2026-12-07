package quality

import (
	"strings"
	"unicode/utf8"
)

// 本文件从 super-novel-writer skill 的 scripts/tracking_state.py（v2.10 P2）移植。
//
// 双时间线未卜先知检测：作者建立事实的章号（全知）vs 揭示给读者的章号。
// 若某章正文引用了一个「读者尚未得知」的事实 → 角色未卜先知 → 剧透/逻辑漏洞。
//
// 设计契约（与 quality.go 一致）：仅返事实，不阻断；是否阻断由调用方裁定。
// 零依赖、零 LLM、纯字符串规范化匹配。

// RegisteredFact 是一条已登记事实的双时间线记录。
type RegisteredFact struct {
	Fact     string `json:"fact"`      // 事实文本（登记时的措辞）
	AuthorCh int    `json:"author_ch"` // 作者建立该事实的章号（全知视角）
	// RevealCh 揭示给读者的章号；0 表示尚未揭示（任何章节引用都属未卜先知）。
	RevealCh int `json:"reveal_ch"`
}

// PrematureHit 是一条未卜先知命中。
type PrematureHit struct {
	Fact     string `json:"fact"`      // 被引用的已登记事实
	RevealCh int    `json:"reveal_ch"` // 计划揭示章号（0=尚未揭示）
}

// minFactRunes 低于此长度的规范化事实不参与子串匹配（防「他」误命中一切）。
const minFactRunes = 2

// NormalizeFact 规范化事实文本：去标点空白、转小写，便于跨措辞匹配。
func NormalizeFact(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isContentRune(r) {
			b.WriteRune(r)
		}
	}
	return strings.ToLower(b.String())
}

// CheckPremature 检测本章引用的事实中，有哪些「读者尚未得知」→ 未卜先知。
//
// facts 是本章正文/对白中引用的事实文本（措辞可与登记时不同）。
// 匹配策略：规范化后双向子串包含（登记事实 ⊆ 引用 或反之），覆盖时态/视角/
// 省略导致的措辞差异；未登记的事实不报（防误杀）。
// 返回命中列表（不含未命中的引用）。
func CheckPremature(registered []RegisteredFact, currentCh int, facts []string) []PrematureHit {
	if len(registered) == 0 || len(facts) == 0 {
		return nil
	}
	// 规范化引用一次，避免每个事实重复算
	type normRef struct{ src, norm string }
	refs := make([]normRef, 0, len(facts))
	for _, f := range facts {
		n := NormalizeFact(f)
		if n != "" {
			refs = append(refs, normRef{src: f, norm: n})
		}
	}
	if len(refs) == 0 {
		return nil
	}

	var hits []PrematureHit
	for _, reg := range registered {
		nf := NormalizeFact(reg.Fact)
		if nf == "" {
			continue
		}
		for _, ref := range refs {
			if !factMatches(nf, ref.norm) {
				continue
			}
			// 命中：判断读者是否已知
			if reg.RevealCh == 0 || reg.RevealCh > currentCh {
				hits = append(hits, PrematureHit{Fact: reg.Fact, RevealCh: reg.RevealCh})
			}
			break // 该登记事实已判定，不再匹配其它引用
		}
	}
	return hits
}

// runeLen 返回字符数（Go len 是字节数；所有字数语义用 runeLen）。
func runeLen(s string) int { return utf8.RuneCountInString(s) }

// factMatches 判定规范化后的登记事实与引用是否指同一事实。
// 精确相等，或（双方长度均 ≥minFactRunes 时）双向子串包含。
func factMatches(normFact, normRef string) bool {
	if normFact == normRef {
		return true
	}
	if runeLen(normFact) < minFactRunes || runeLen(normRef) < minFactRunes {
		return false
	}
	return strings.Contains(normRef, normFact) || strings.Contains(normFact, normRef)
}
