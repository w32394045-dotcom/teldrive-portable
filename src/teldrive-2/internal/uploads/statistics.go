package uploads

import (
	"context"
	"fmt"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/db/sqlcgen"
	"github.com/tgdrive/teldrive/v2/internal/dbtypes"
)

type DailyStatistic struct {
	Date           time.Time
	UploadedBytes  int64
	CompletedFiles int64
}

func (s *Service) Statistics(ctx context.Context, userID int64, days int32) ([]DailyStatistic, error) {
	if s == nil || s.queries == nil || userID <= 0 || days < 1 || days > 366 {
		return nil, ErrInvalidInput
	}
	rows, err := s.queries.ListUploadDailyStatistics(ctx, sqlcgen.ListUploadDailyStatisticsParams{
		Days: days, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("query upload statistics: %w", err)
	}
	items := make([]DailyStatistic, 0, len(rows))
	for _, row := range rows {
		day, parseErr := time.Parse("2006-01-02", dbtypes.String(row.Day))
		if parseErr != nil {
			return nil, fmt.Errorf("query upload statistics: invalid day %v", row.Day)
		}
		items = append(items, DailyStatistic{
			Date: day, UploadedBytes: int64(row.UploadedBytes), CompletedFiles: int64(row.CompletedFiles),
		})
	}
	return items, nil
}
