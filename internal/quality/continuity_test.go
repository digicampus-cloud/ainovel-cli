package quality

import "testing"

// 对齐 skill scripts/tests/test_tracking_state.py 的未卜先知检测用例。
// 双时间线：作者建立章号 vs 揭示给读者章号；引用读者尚未得知的事实 = 未卜先知。

func TestNormalizeStripsPunctAndLower(t *testing.T) {
	if got := NormalizeFact("老K，是师父的旧识！"); got != "老k是师父的旧识" {
		t.Errorf("规范化应去标点并小写，得到 %q", got)
	}
}

func TestPrematureExactMatchDetected(t *testing.T) {
	reg := []RegisteredFact{{Fact: "碎片有3片", AuthorCh: 5, RevealCh: 50}}
	hits := CheckPremature(reg, 30, []string{"碎片有3片"})
	if len(hits) != 1 {
		t.Fatalf("应命中 1 条未卜先知，得到 %d", len(hits))
	}
	if hits[0].RevealCh != 50 {
		t.Errorf("reveal_ch 应 50，得到 %d", hits[0].RevealCh)
	}
}

func TestPrematureNoHitAfterReveal(t *testing.T) {
	reg := []RegisteredFact{{Fact: "碎片有3片", AuthorCh: 5, RevealCh: 50}}
	// ch60 读者已知了，引用合法
	hits := CheckPremature(reg, 60, []string{"碎片有3片"})
	if len(hits) != 0 {
		t.Errorf("揭示后引用不应命中，得到 %d", len(hits))
	}
}

func TestPrematureUnrevealedNone(t *testing.T) {
	reg := []RegisteredFact{{Fact: "暗面存在", AuthorCh: 8, RevealCh: 0}}
	// RevealCh=0 表示尚未揭示 → 任何章节引用都未卜先知
	hits := CheckPremature(reg, 40, []string{"暗面存在"})
	if len(hits) != 1 {
		t.Errorf("未揭示(RevealCh=0)引用应命中，得到 %d", len(hits))
	}
}

func TestPrematureMatchesDifferentWording(t *testing.T) {
	// 引用是登记事实的扩写（含原事实为连续子串）——原精确匹配会漏报
	reg := []RegisteredFact{{Fact: "老K是师父的旧识", AuthorCh: 5, RevealCh: 50}}
	hits := CheckPremature(reg, 30, []string{"他终于确认老K是师父的旧识这件事"})
	if len(hits) != 1 {
		t.Errorf("扩写措辞应仍命中，得到 %d", len(hits))
	}
}

func TestPrematureRegisteredSubstringOfReference(t *testing.T) {
	// 引用是登记事实的省略（引用 ⊆ 登记）也应命中
	reg := []RegisteredFact{{Fact: "碎片共有三片散落四方", AuthorCh: 5, RevealCh: 50}}
	hits := CheckPremature(reg, 30, []string{"碎片共有三片"})
	if len(hits) != 1 {
		t.Errorf("省略措辞应仍命中，得到 %d", len(hits))
	}
}

func TestPrematureIgnoresUntrackedFact(t *testing.T) {
	// 未登记的事实不误报
	hits := CheckPremature(nil, 10, []string{"随便什么"})
	if len(hits) != 0 {
		t.Errorf("未登记事实不应误报，得到 %d", len(hits))
	}
}

func TestPrematureSingleCharNoFalsePositive(t *testing.T) {
	// 单字事实不参与子串匹配（"他"会误命中一切），防误杀
	reg := []RegisteredFact{{Fact: "他", AuthorCh: 5, RevealCh: 50}}
	hits := CheckPremature(reg, 10, []string{"他缓缓握紧了剑"})
	if len(hits) != 0 {
		t.Errorf("单字事实不应子串误杀，得到 %d", len(hits))
	}
}

func TestPrematureEmptyReferenceNoHit(t *testing.T) {
	reg := []RegisteredFact{{Fact: "碎片有3片", AuthorCh: 5, RevealCh: 50}}
	if got := CheckPremature(reg, 30, nil); len(got) != 0 {
		t.Errorf("空引用不应命中，得到 %d", len(got))
	}
	if got := CheckPremature(reg, 30, []string{"", "  "}); len(got) != 0 {
		t.Errorf("空串引用不应命中，得到 %d", len(got))
	}
}
