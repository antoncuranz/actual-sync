package domain

type SyncRuleResult struct {
	RuleKey     string `json:"ruleKey"`
	Status      string `json:"status"`
	Created     int    `json:"created"`
	Updated     int    `json:"updated"`
	Deleted     int    `json:"deleted"`
	SourceCount int    `json:"sourceCount"`
	TargetCount int    `json:"targetCount"`
	Error       string `json:"error,omitempty"`
}

type SyncRunResult struct {
	Status      string           `json:"status"`
	Created     int              `json:"created"`
	Updated     int              `json:"updated"`
	Deleted     int              `json:"deleted"`
	RuleCount   int              `json:"ruleCount"`
	FailedRules int              `json:"failedRules"`
	Results     []SyncRuleResult `json:"results"`
}
