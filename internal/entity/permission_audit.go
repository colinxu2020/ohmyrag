//
//  Copyright 2026 The ohmyrag Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

package entity

// Retrieval audit purposes.
const (
	RetrievalPurposeDisplay = "display"        // results shown to the employee
	RetrievalPurposeModel   = "model"          // passages sent to a cloud model
	RetrievalPurposeTest    = "retrieval_test" // a dataset manager's retrieval test
)

// RetrievalAudit records one employee search, including the question asked.
// It holds personal data: only super admins read it, and rows older than the
// retention period (phase1.retrieval_audit_days, default 30) are deleted.
type RetrievalAudit struct {
	ID         string `gorm:"column:id;size:32;primaryKey" json:"id"`
	TenantID   string `gorm:"column:tenant_id;size:32;not null;index" json:"tenant_id"`
	UserID     string `gorm:"column:user_id;size:32;not null;index" json:"user_id"`
	EmployeeID string `gorm:"column:employee_id;size:36;not null;index" json:"employee_id"`
	Purpose    string `gorm:"column:purpose;size:16;not null;index" json:"purpose"`
	// Provider is the cloud model the passages went to, for model-bound searches.
	Provider string `gorm:"column:provider;size:16;not null;default:''" json:"provider"`
	Query    string `gorm:"column:query;type:longtext;not null" json:"query"`
	// DatasetIDs and DocumentIDs are comma-separated: the datasets searched and
	// the documents whose passages were returned.
	DatasetIDs  string `gorm:"column:dataset_ids;type:longtext;not null" json:"dataset_ids"`
	DocumentIDs string `gorm:"column:document_ids;type:longtext;not null" json:"document_ids"`
	HitCount    int    `gorm:"column:hit_count;not null;default:0" json:"hit_count"`
	BaseModel
}

// TableName specifies the table name.
func (RetrievalAudit) TableName() string { return "retrieval_audit" }

// GrantAudit records one change to who may read a dataset's or a document's
// passages (owner department, allowed providers, ACL mode, grants). It is
// written in the same transaction as the change and kept indefinitely.
type GrantAudit struct {
	ID           string `gorm:"column:id;size:32;primaryKey" json:"id"`
	TenantID     string `gorm:"column:tenant_id;size:32;not null;index" json:"tenant_id"`
	UserID       string `gorm:"column:user_id;size:32;not null;index" json:"user_id"`
	EmployeeID   string `gorm:"column:employee_id;size:36;not null;index" json:"employee_id"`
	ResourceKind string `gorm:"column:resource_kind;size:16;not null;index:idx_grant_audit_resource,priority:1" json:"resource_kind"`
	ResourceID   string `gorm:"column:resource_id;size:32;not null;index:idx_grant_audit_resource,priority:2" json:"resource_id"`
	// Before and After hold the changed fields only.
	Before JSONMap `gorm:"column:before;type:longtext" json:"before"`
	After  JSONMap `gorm:"column:after;type:longtext" json:"after"`
	BaseModel
}

// TableName specifies the table name.
func (GrantAudit) TableName() string { return "grant_audit" }
