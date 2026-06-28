package model

import "time"

// TaskType 任务类型模板
type TaskType struct {
	ID              int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	TypeCode        int        `json:"typeCode" gorm:"uniqueIndex"`
	Name            string     `json:"name" gorm:"size:128"`
	IdentityPrefix  string     `json:"identityPrefix" gorm:"size:64"`
	ImageConfig     string     `json:"imageConfig" gorm:"type:text"`
	IoConfig        string     `json:"ioConfig" gorm:"type:text"`
	StartCmdConfig  string     `json:"startCmdConfig" gorm:"type:text"`
	EnvConfig       string     `json:"envConfig" gorm:"type:text"`
	ResourceConfig  string     `json:"resourceConfig" gorm:"type:text"`
	JobConfig       string     `json:"jobConfig" gorm:"type:text"`
	InputDataConfig string     `json:"inputDataConfig" gorm:"type:text"`
	CallbackURL     string     `json:"callbackUrl" gorm:"size:512"`
	CreateBy        string     `json:"createBy" gorm:"size:64"`
	CreateTime      *time.Time `json:"createTime"`
	Remark          string     `json:"remark" gorm:"size:512"`
	Status          int        `json:"status" gorm:"default:1"`
}

func (TaskType) TableName() string {
	return "task_type"
}
