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

// Grant targets. A dataset grant is the default for every document in the
// dataset; a document grant applies only while that document overrides
// (Document.ACLMode == ACLModeOverride).
const (
	GrantResourceDataset  = "dataset"
	GrantResourceDocument = "document"
)

// Document ACL modes.
const (
	// ACLModeInherit uses the dataset's grants and allowed providers.
	ACLModeInherit = "inherit"
	// ACLModeOverride uses the document's own grants and allowed providers.
	ACLModeOverride = "override"
)

// DefaultAllowedProviders is the cloud model passages may go to unless a
// dataset says otherwise (company decision: new documents may go to DeepSeek).
const DefaultAllowedProviders = "deepseek"

// ResourceGrant lets one principal read a dataset's documents or one document.
//
// PrincipalTag uses the company identity service's form: u:<user UUID>,
// g:<group UUID> or d:<department UUID>. A department grant covers its whole
// subtree because an employee's tags list every ancestor department.
type ResourceGrant struct {
	ID           string `gorm:"column:id;size:32;primaryKey" json:"id"`
	ResourceKind string `gorm:"column:resource_kind;size:16;not null;uniqueIndex:idx_resource_grant_target_principal,priority:1;index:idx_resource_grant_target,priority:1" json:"resource_kind"`
	ResourceID   string `gorm:"column:resource_id;size:32;not null;uniqueIndex:idx_resource_grant_target_principal,priority:2;index:idx_resource_grant_target,priority:2" json:"resource_id"`
	PrincipalTag string `gorm:"column:principal_tag;size:40;not null;uniqueIndex:idx_resource_grant_target_principal,priority:3;index:idx_resource_grant_principal_tag" json:"principal_tag"`
	CreatedBy    string `gorm:"column:created_by;size:32;not null;default:''" json:"created_by"`
	BaseModel
}

// TableName specifies the table name.
func (ResourceGrant) TableName() string {
	return "resource_grant"
}
