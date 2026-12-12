/*
 *  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
 *
 *  Licensed under the Apache License, Version 2.0 (the "License");
 *  you may not use this file except in compliance with the License.
 *  You may obtain a copy of the License at
 *
 *      http://www.apache.org/licenses/LICENSE-2.0
 *
 *  Unless required by applicable law or agreed to in writing, software
 *  distributed under the License is distributed on an "AS IS" BASIS,
 *  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  See the License for the specific language governing permissions and
 *  limitations under the License.
 */

import { EnterpriseOperatorIconMap } from '@/ee/components/operator-icon';
import { cn } from '@/lib/utils';
import {
  Columns3Cog,
  LucideBlocks,
  LucideFile,
  LucideFilePlay,
  LucideFileStack,
  LucideHeading,
  LucideListPlus,
} from 'lucide-react';
import { Operator } from '../constants/agent';

interface IProps {
  name: Operator;
  className?: string;
}

export const LucideIconMap = {
  [Operator.Compiler]: Columns3Cog,
  [Operator.File]: LucideFile,
  [Operator.Parser]: LucideFilePlay,
  [Operator.Tokenizer]: LucideListPlus,
  [Operator.GeneralChunker]: LucideBlocks,
  [Operator.TokenChunker]: LucideBlocks,
  [Operator.TitleChunker]: LucideHeading,
  [Operator.Extractor]: LucideFileStack,
};

export default function OperatorIcon({ name, className }: IProps) {
  const Icon =
    LucideIconMap[name as keyof typeof LucideIconMap] ??
    EnterpriseOperatorIconMap[name];
  return Icon ? <Icon className={cn('size-5', className)} /> : null;
}
