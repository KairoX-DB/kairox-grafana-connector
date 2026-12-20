import { DataSourcePlugin } from '@grafana/data';
import { DataSource } from './datasource';
import { ConfigEditor } from './components/ConfigEditor';
import { QueryEditor } from './components/QueryEditor';
import { KairoxDataSourceOptions, KairoxQuery } from './types';

export const plugin = new DataSourcePlugin<DataSource, KairoxQuery, KairoxDataSourceOptions>(DataSource)
  .setConfigEditor(ConfigEditor)
  .setQueryEditor(QueryEditor);
