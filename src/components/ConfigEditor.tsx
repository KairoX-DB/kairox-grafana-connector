import React, { ChangeEvent } from 'react';
import { css } from '@emotion/css';
import { DataSourcePluginOptionsEditorProps, GrafanaTheme2, SelectableValue } from '@grafana/data';
import { InlineField, Input, SecretInput, Select, Switch, useStyles2 } from '@grafana/ui';

import { DEFAULT_TIMEOUT_SECONDS } from '../query';
import { AuthType, KairoxDataSourceOptions, KairoxSecureJsonData } from '../types';

interface Props extends DataSourcePluginOptionsEditorProps<KairoxDataSourceOptions, KairoxSecureJsonData> {}

const AUTH_OPTIONS: Array<SelectableValue<AuthType>> = [
  { label: 'None', value: 'none', description: 'No credentials (KairoX authentication disabled)' },
  { label: 'API key', value: 'apiKey', description: 'KairoX API key sent as a Bearer token' },
  { label: 'Basic auth', value: 'basic', description: 'Username and password (or an API key as the password)' },
];

const getStyles = (theme: GrafanaTheme2) => ({
  container: css({
    maxWidth: '860px',
  }),
  hint: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.bodySmall.fontSize,
    lineHeight: theme.typography.bodySmall.lineHeight,
    marginTop: theme.spacing(1),
    maxWidth: '720px',
  }),
});

export function ConfigEditor({ onOptionsChange, options }: Props) {
  const styles = useStyles2(getStyles);
  const { jsonData, secureJsonFields, secureJsonData } = options;
  const authType: AuthType = jsonData.authType ?? 'none';

  const onURLChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({
      ...options,
      url: event.target.value,
    });
  };

  const onAuthTypeChange = (value: SelectableValue<AuthType>) => {
    if (!value.value) {
      return;
    }
    onOptionsChange({
      ...options,
      jsonData: {
        ...jsonData,
        authType: value.value,
      },
    });
  };

  const onBasicUserChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({
      ...options,
      jsonData: {
        ...jsonData,
        basicUser: event.target.value,
      },
    });
  };

  const onAPIKeyChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({
      ...options,
      secureJsonData: {
        ...secureJsonData,
        apiKey: event.target.value,
      },
    });
  };

  const onResetAPIKey = () => {
    onOptionsChange({
      ...options,
      secureJsonFields: {
        ...secureJsonFields,
        apiKey: false,
      },
      secureJsonData: {
        ...secureJsonData,
        apiKey: '',
      },
    });
  };

  const onBasicPasswordChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({
      ...options,
      secureJsonData: {
        ...secureJsonData,
        basicAuthPassword: event.target.value,
      },
    });
  };

  const onResetBasicPassword = () => {
    onOptionsChange({
      ...options,
      secureJsonFields: {
        ...secureJsonFields,
        basicAuthPassword: false,
      },
      secureJsonData: {
        ...secureJsonData,
        basicAuthPassword: '',
      },
    });
  };

  const onTLSSkipVerifyChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({
      ...options,
      jsonData: {
        ...jsonData,
        tlsSkipVerify: event.currentTarget.checked,
      },
    });
  };

  const onTimeoutChange = (event: ChangeEvent<HTMLInputElement>) => {
    const raw = event.target.value;
    const parsed = Number(raw);
    onOptionsChange({
      ...options,
      jsonData: {
        ...jsonData,
        timeoutSeconds: raw === '' || !Number.isFinite(parsed) ? undefined : parsed,
      },
    });
  };

  return (
    <div className={styles.container}>
      <InlineField
        htmlFor="config-editor-url"
        label="URL"
        labelWidth={22}
        tooltip="Root URL of your KairoX server, for example http://localhost:8080"
        required
      >
        <Input
          id="config-editor-url"
          data-testid="kairox-url-input"
          value={options.url ?? ''}
          placeholder="http://localhost:8080"
          width={50}
          onChange={onURLChange}
        />
      </InlineField>

      <InlineField
        htmlFor="config-editor-auth-type"
        label="Authentication"
        labelWidth={22}
        tooltip="How Grafana authenticates to KairoX."
      >
        <Select
          inputId="config-editor-auth-type"
          value={authType}
          options={AUTH_OPTIONS}
          width={24}
          onChange={onAuthTypeChange}
        />
      </InlineField>

      {authType === 'apiKey' && (
        <InlineField
          htmlFor="config-editor-api-key"
          label="API key"
          labelWidth={22}
          tooltip="KairoX API key (starts with kx_). A read-only key is recommended."
          required
        >
          <SecretInput
            id="config-editor-api-key"
            isConfigured={Boolean(secureJsonFields?.apiKey)}
            value={secureJsonData?.apiKey ?? ''}
            placeholder="kx_..."
            width={50}
            onChange={onAPIKeyChange}
            onReset={onResetAPIKey}
          />
        </InlineField>
      )}

      {authType === 'basic' && (
        <>
          <InlineField htmlFor="config-editor-basic-user" label="Username" labelWidth={22} required>
            <Input
              id="config-editor-basic-user"
              value={jsonData.basicUser ?? ''}
              placeholder="Username"
              width={30}
              onChange={onBasicUserChange}
            />
          </InlineField>
          <InlineField
            htmlFor="config-editor-basic-password"
            label="Password"
            labelWidth={22}
            tooltip="The account password, or an API key when using a key with Basic auth."
            required
          >
            <SecretInput
              id="config-editor-basic-password"
              isConfigured={Boolean(secureJsonFields?.basicAuthPassword)}
              value={secureJsonData?.basicAuthPassword ?? ''}
              placeholder="Password or API key"
              width={30}
              onChange={onBasicPasswordChange}
              onReset={onResetBasicPassword}
            />
          </InlineField>
        </>
      )}

      <InlineField
        htmlFor="config-editor-tls-skip-verify"
        label="Skip TLS verify"
        labelWidth={22}
        tooltip="Skip TLS certificate verification. Only use this with self-signed certificates you trust."
      >
        <Switch
          id="config-editor-tls-skip-verify"
          value={Boolean(jsonData.tlsSkipVerify)}
          onChange={onTLSSkipVerifyChange}
        />
      </InlineField>

      <InlineField
        htmlFor="config-editor-timeout"
        label="Timeout"
        labelWidth={22}
        tooltip="Timeout for KairoX requests, in seconds (1-300)."
      >
        <Input
          id="config-editor-timeout"
          type="number"
          min={1}
          max={300}
          step={1}
          width={10}
          value={jsonData.timeoutSeconds ?? DEFAULT_TIMEOUT_SECONDS}
          onChange={onTimeoutChange}
        />
      </InlineField>

      <div className={styles.hint}>
        Use a KairoX API key with read-only permission for dashboards. Credentials are stored as secure data source
        settings and are only sent to the KairoX backend.
      </div>
    </div>
  );
}
