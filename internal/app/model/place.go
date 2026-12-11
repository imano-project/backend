package model

import "time"

type Place struct {
	UserID             string                    `dynamodbav:"userId"`             // ユーザーID
	PlaceID            string                    `dynamodbav:"placeId"`            // 場所ID
	Name               string                    `dynamodbav:"name"`               // 場所名称
	Type               string                    `dynamodbav:"type"`               // 場所種別
	Latitude           float64                   `dynamodbav:"latitude"`           // 緯度
	Longitude          float64                   `dynamodbav:"longitude"`          // 経度
	Address            string                    `dynamodbav:"address"`            // 住所
	VisitPatterns      map[string][]VisitPattern `dynamodbav:"visitPatterns"`      // 訪問傾向（"1" が月曜、"7" が日曜）
	AverageStayMinutes float64                   `dynamodbav:"averageStayMinutes"` // 平均滞在時間（分）
	CreatedAt          time.Time                 `dynamodbav:"createdAt"`          // 登録日時
	UpdatedAt          time.Time                 `dynamodbav:"updatedAt"`          // 更新日時
}

type VisitPattern struct {
	StartTime       string `dynamodbav:"startTime"`       // 訪問開始時間帯（現地時刻の HH:00）
	PreviousPlaceID string `dynamodbav:"previousPlaceId"` // 直前の滞在場所ID
	VisitCount      int    `dynamodbav:"visitCount"`      // 訪問回数
}
