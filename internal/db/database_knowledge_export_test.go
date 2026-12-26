package db

import "strings"

// ExplainAgentChunksWithoutVectorForTest is how PostgreSQL would answer what
// is still waiting for a vector, the list and then the count.
func ExplainAgentChunksWithoutVectorForTest(tx Transaction, agentId, model string, limit int) (string, string, error) {
	connection := tx.(*transaction).tx
	var listPlan, countPlan []string
	if err := connection.Raw("EXPLAIN "+chunksWithoutVectorQuery, agentId, model, limit, agentId, model, limit, limit).Scan(&listPlan).Error; err != nil {
		return "", "", err
	}
	if err := connection.Raw("EXPLAIN "+chunksWithoutVectorCountQuery, agentId, model, agentId, model).Scan(&countPlan).Error; err != nil {
		return "", "", err
	}
	return strings.Join(listPlan, "\n"), strings.Join(countPlan, "\n"), nil
}
