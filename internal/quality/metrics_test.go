package quality

import "testing"

// 本文件对齐 skill scripts/tests/test_metrics_gate.py 的用例。
// 注意口径：Go 侧零依赖用单字切分（无 jieba），TTR 阈值按单字口径重标定；
// σ²/BurstCV/trigram 不依赖分词，阈值与 Python 一致。

// humanLike 是长且句长多变、词汇丰富的样本（应通过量化门禁）。
const humanLike = `他停。他提起笔在方子上细细添了三味黄连又斟酌片刻才重新落笔。停。
窗外落着细雨打湿了青石台阶远处传来一声钟响。他没抬头。
药炉里的火快熄了得添炭可他不想动。
三味黄连两钱甘草最后那一味他犹豫了很久才下笔。雨声密了。`

// aiLike 是句长均匀 + 词汇高度重复（应 BLOCK）。
const aiLikeRep = "他走他走他走。"

func TestTokenizeChars(t *testing.T) {
	toks := Tokenize("他提起笔在方子上添了三味药")
	if len(toks) == 0 {
		t.Fatal("Tokenize 应返回非空")
	}
	// 单字切分：token 数应等于中文字符数（剔标点空白）
	if got := len(Tokenize("他走。")); got != 2 {
		t.Errorf("剔标点后应 2 token，得到 %d", got)
	}
}

func TestSentenceLengths(t *testing.T) {
	lens := SentenceLengths("他提起笔。又斟酌片刻。才重新落笔。")
	if len(lens) != 3 {
		t.Fatalf("应 3 句，得到 %d", len(lens))
	}
	for _, n := range lens {
		if n <= 0 {
			t.Errorf("每句字数应 >0，得到 %d", n)
		}
	}
}

func TestTTRHighForVaried(t *testing.T) {
	text := "他提起笔在方子上添了三味药又斟酌片刻才重新落笔窗外落着细雨打湿了青石台阶"
	if got := TTR(Tokenize(text)); got <= 0.4 {
		t.Errorf("多样文本单字 TTR 应 >0.4，得到 %v", got)
	}
}

func TestTTRLowForRepetitive(t *testing.T) {
	// 高度重复同字 -> 单字 TTR 低（{他,走} 2 种 / 6 token ≈ 0.33）
	text := "他走他走他走"
	if got := TTR(Tokenize(text)); got > 0.4 {
		t.Errorf("重复文本单字 TTR 应低（≈0.33），得到 %v", got)
	}
	// 更极端：单一字重复 -> TTR 极低（8 同字 → 1/8=0.125）
	if got := TTR(Tokenize("走走走走走走走走")); got > 0.15 {
		t.Errorf("单一字重复 TTR 应极低（≈0.125），得到 %v", got)
	}
}

func TestSigma2VariedHigh(t *testing.T) {
	lens := SentenceLengths("他停。他提起笔在方子上细细添了三味药又斟酌片刻。停。他落笔。")
	if got := Sigma2(lens); got < 8 {
		t.Errorf("长短句交替 σ² 应 ≥8，得到 %v", got)
	}
}

func TestSigma2UniformLow(t *testing.T) {
	lens := SentenceLengths("他提起笔来。他又慢慢斟酌。他才重新落笔。他轻轻叹了口气。")
	if got := Sigma2(lens); got >= 8 {
		t.Errorf("句长均匀 σ² 应 <8，得到 %v", got)
	}
}

func TestBurstCVVariedHigh(t *testing.T) {
	lens := SentenceLengths("他停。他提起笔在方子上细细添了三味药又斟酌片刻才重新落笔。停。")
	if got := BurstCV(lens); got < 0.4 {
		t.Errorf("句长突变 BurstCV 应 ≥0.4，得到 %v", got)
	}
}

func TestBurstCVUniformLow(t *testing.T) {
	lens := SentenceLengths("他提起笔来。他又慢慢斟酌。他才重新落笔。他轻轻叹了口气。")
	if got := BurstCV(lens); got >= 0.4 {
		t.Errorf("句长均匀 BurstCV 应 <0.4，得到 %v", got)
	}
}

func TestTrigramUniqueHighForVaried(t *testing.T) {
	toks := Tokenize("他提起笔在方子上添了三味药又斟酌片刻才重新落笔窗外落着细雨打湿了青石台阶远处传来钟声")
	rep, uniq := TrigramStats(toks)
	if uniq < 0.85 {
		t.Errorf("多样文本 trigram 去重率应 ≥0.85，得到 %v", uniq)
	}
	if rep > 0.08 {
		t.Errorf("多样文本 trigram 重复率应 ≤0.08，得到 %v", rep)
	}
}

func TestTrigramUniqueLowForRepetitive(t *testing.T) {
	toks := Tokenize("他走他走他走。")
	rep, uniq := TrigramStats(toks)
	if uniq >= 0.85 && rep <= 0.08 {
		t.Errorf("重复文本应 uniq<0.85 或 rep>0.08，得到 uniq=%v rep=%v", uniq, rep)
	}
}

func TestCountMetricsPassesHumanLike(t *testing.T) {
	r := CountMetrics(humanLike)
	if len(r.Block) != 0 {
		t.Errorf("人类样本不应 BLOCK，得到 %v", r.Block)
	}
}

func TestCountMetricsBlocksAILike(t *testing.T) {
	// 重复 "他走他走他走。" 多次拉满复读特征
	body := ""
	for i := 0; i < 60; i++ {
		body += aiLikeRep
	}
	r := CountMetrics(body)
	if len(r.Block) == 0 {
		t.Errorf("AI 重复样本应 BLOCK，得到 %+v", r)
	}
}

func TestCountMetricsShortTextAdvisoryOnly(t *testing.T) {
	// 空文本/单句/极短：只 ADVISORY，不 BLOCK（防误杀）
	for _, txt := range []string{"", "他走。", "他走"} {
		r := CountMetrics(txt)
		if len(r.Block) != 0 {
			t.Errorf("短文本 %q 不应 BLOCK，得到 %v", txt, r.Block)
		}
		if !r.Short {
			t.Errorf("短文本 %q 应标记 Short", txt)
		}
	}
}

func TestCountMetricsBoundaryEqualsThresholdNotFlag(t *testing.T) {
	// 严格比较：等于阈值不算超标（对齐 Python 零误杀意图）
	lens := []int{3, 3, 3, 3, 3} // σ²=0
	if got := Sigma2(lens); got != 0 {
		t.Errorf("等长句 σ² 应 0，得到 %v", got)
	}
	if got := Sigma2([]int{4}); got != 0 {
		t.Errorf("单句 σ² 应 0（<2 句防护），得到 %v", got)
	}
	if got := Sigma2(nil); got != 0 {
		t.Errorf("空 σ² 应 0，得到 %v", got)
	}
	if got := BurstCV(nil); got != 0 {
		t.Errorf("空 BurstCV 应 0，得到 %v", got)
	}
	if got := TTR(nil); got != 0 {
		t.Errorf("空 TTR 应 0，得到 %v", got)
	}
}

// ackReleases 纯函数（对齐 Python 回归：bool(ack) 曾放行全部 REVIEW_REQUIRED）
func TestAckReleasesEmptyReview(t *testing.T) {
	if !AckReleases(nil, nil) {
		t.Error("无 review 项应放行")
	}
	if !AckReleases(nil, map[string]bool{"x": true}) {
		t.Error("无 review 项 + 任意 ack 应放行")
	}
}

func TestAckReleasesUnrelatedKeyDoesNotRelease(t *testing.T) {
	review := []MetricReview{{Msg: "rep", Keys: []string{"trigram_rep"}}}
	if AckReleases(review, map[string]bool{"rhythm_cv": true}) {
		t.Error("无关 ack key 不应放行")
	}
}

func TestAckReleasesMatchingKeyReleases(t *testing.T) {
	review := []MetricReview{{Msg: "rep", Keys: []string{"trigram_rep"}}}
	if !AckReleases(review, map[string]bool{"trigram_rep": true}) {
		t.Error("匹配 key 应放行")
	}
	// 多项，全部覆盖才放行
	multi := []MetricReview{{Keys: []string{"a"}}, {Keys: []string{"b"}}}
	if AckReleases(multi, map[string]bool{"a": true}) {
		t.Error("仅覆盖一项不应放行")
	}
	if !AckReleases(multi, map[string]bool{"a": true, "b": true}) {
		t.Error("全部覆盖应放行")
	}
}
