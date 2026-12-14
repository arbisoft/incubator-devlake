/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

import { useId } from 'react';

import { Actions, Adornment, Body, Count, Description, Head, HeadCopy, Root, Title, TitleRow } from './styled';
import type { SectionCardProps } from './types';

export const SectionCard = ({
  title,
  titleAdornment,
  count,
  description,
  actions,
  fill = false,
  singleLineHead = false,
  children,
}: SectionCardProps) => {
  const titleId = useId();
  return (
    <Root aria-labelledby={titleId} $fill={fill}>
      <Head $single={singleLineHead}>
        <HeadCopy $single={singleLineHead}>
          <TitleRow>
            <Title id={titleId} $single={singleLineHead}>
              {title}
            </Title>
            {count !== undefined && <Count>{count}</Count>}
            {titleAdornment && <Adornment>{titleAdornment}</Adornment>}
          </TitleRow>
          {description && (
            <Description $single={singleLineHead} title={singleLineHead ? description : undefined}>
              {description}
            </Description>
          )}
        </HeadCopy>
        {actions && <Actions $single={singleLineHead}>{actions}</Actions>}
      </Head>
      <Body $fill={fill}>{children}</Body>
    </Root>
  );
};
