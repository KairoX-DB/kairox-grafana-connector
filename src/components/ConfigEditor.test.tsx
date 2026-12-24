import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { createTheme, ThemeContext } from '@grafana/data';

import { ConfigEditor } from './ConfigEditor';

jest.mock('@grafana/runtime', () => ({
  config: { secureSocksDSProxyEnabled: false },
}));

const runtimeConfig = (jest.requireMock('@grafana/runtime') as { config: { secureSocksDSProxyEnabled: boolean } })
  .config;

type EditorProps = Parameters<typeof ConfigEditor>[0];

function renderEditor(overrides: Record<string, unknown> = {}, onOptionsChange = jest.fn()) {
  const options = {
    id: 1,
    uid: 'kairox',
    type: 'kairox-datasource',
    name: 'KairoX',
    url: '',
    access: 'proxy',
    basicAuth: false,
    basicAuthUser: '',
    database: '',
    withCredentials: false,
    isDefault: false,
    jsonData: {},
    secureJsonFields: {},
    secureJsonData: {},
    ...overrides,
  };

  const props = { options, onOptionsChange } as unknown as EditorProps;
  const view = render(
    <ThemeContext.Provider value={createTheme()}>
      <ConfigEditor {...props} />
    </ThemeContext.Provider>
  );

  return { ...view, onOptionsChange };
}

function lastOptions(onOptionsChange: jest.Mock) {
  return onOptionsChange.mock.calls[onOptionsChange.mock.calls.length - 1][0];
}

describe('ConfigEditor', () => {
  it('renders the URL, TLS and timeout fields with defaults', () => {
    renderEditor({ url: 'http://localhost:8080' });

    expect(screen.getByLabelText(/URL/)).toHaveValue('http://localhost:8080');
    expect(screen.getByLabelText(/Timeout/)).toHaveValue(30);
    expect(screen.queryByLabelText(/API key/)).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Username/)).not.toBeInTheDocument();
  });

  it('updates the URL, timeout and TLS skip verify setting', () => {
    const { onOptionsChange } = renderEditor({ url: 'http://localhost:8080' });

    fireEvent.change(screen.getByLabelText(/URL/), { target: { value: 'https://kairox.example.com' } });
    expect(lastOptions(onOptionsChange).url).toBe('https://kairox.example.com');

    fireEvent.change(screen.getByLabelText(/Timeout/), { target: { value: '45' } });
    expect(lastOptions(onOptionsChange).jsonData.timeoutSeconds).toBe(45);

    fireEvent.change(screen.getByLabelText(/Timeout/), { target: { value: '' } });
    expect(lastOptions(onOptionsChange).jsonData.timeoutSeconds).toBeUndefined();

    fireEvent.click(screen.getByLabelText(/Skip TLS verify/));
    expect(lastOptions(onOptionsChange).jsonData.tlsSkipVerify).toBe(true);
  });

  it('stores the API key as secure JSON data and can reset it', () => {
    const { onOptionsChange } = renderEditor({
      jsonData: { authType: 'apiKey' },
      secureJsonFields: { apiKey: true },
    });

    const keyInput = screen.getByLabelText(/API key/);
    fireEvent.change(keyInput, { target: { value: 'kx_secret' } });
    expect(lastOptions(onOptionsChange).secureJsonData.apiKey).toBe('kx_secret');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(lastOptions(onOptionsChange).secureJsonFields.apiKey).toBe(false);
    expect(lastOptions(onOptionsChange).secureJsonData.apiKey).toBe('');
  });

  it('stores basic auth user in JSON data and password as secure JSON data', () => {
    const { onOptionsChange } = renderEditor({
      jsonData: { authType: 'basic', basicUser: 'grafana' },
      secureJsonFields: { basicAuthPassword: true },
    });

    expect(screen.queryByLabelText(/API key/)).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText(/Username/), { target: { value: 'readonly-user' } });
    expect(lastOptions(onOptionsChange).jsonData.basicUser).toBe('readonly-user');

    fireEvent.change(screen.getByLabelText(/Password/), { target: { value: 'kx_basic_secret' } });
    expect(lastOptions(onOptionsChange).secureJsonData.basicAuthPassword).toBe('kx_basic_secret');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(lastOptions(onOptionsChange).secureJsonFields.basicAuthPassword).toBe(false);
    expect(lastOptions(onOptionsChange).secureJsonData.basicAuthPassword).toBe('');
  });

  it('keeps the existing skip verify setting working with the new TLS options', () => {
    renderEditor({ jsonData: { tlsSkipVerify: true } });

    expect(screen.getByLabelText(/Skip TLS verify/)).toBeChecked();
    expect(screen.queryByLabelText(/Client cert/)).not.toBeInTheDocument();
  });

  it('stores the default time zone in jsonData', () => {
    const { onOptionsChange } = renderEditor();

    fireEvent.change(screen.getByLabelText(/Default time zone/), { target: { value: 'Asia/Kolkata' } });
    expect(lastOptions(onOptionsChange).jsonData.defaultTimeZone).toBe('Asia/Kolkata');
    expect(screen.getByText(/alerting and other backend-only/)).toBeInTheDocument();
  });

  it('stores the CA certificate as secure data with a reset', () => {
    const { onOptionsChange } = renderEditor({
      jsonData: { tlsAuthWithCACert: true },
      secureJsonFields: { tlsCACert: true },
    });

    fireEvent.change(screen.getByLabelText(/CA cert \(PEM\)/), { target: { value: 'PEM' } });
    expect(lastOptions(onOptionsChange).secureJsonData.tlsCACert).toBe('PEM');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(lastOptions(onOptionsChange).secureJsonFields.tlsCACert).toBe(false);
    expect(lastOptions(onOptionsChange).secureJsonData.tlsCACert).toBe('');
  });

  it('shows the client certificate fields only with TLS client auth', () => {
    const { onOptionsChange } = renderEditor();
    expect(screen.queryByLabelText(/Client cert/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByLabelText(/TLS client auth/));
    expect(lastOptions(onOptionsChange).jsonData.tlsAuth).toBe(true);
  });

  it('stores client cert, key and server name', () => {
    const { onOptionsChange } = renderEditor({
      jsonData: { tlsAuth: true },
      secureJsonFields: { tlsClientKey: true },
    });

    fireEvent.change(screen.getByLabelText(/Server name/), { target: { value: ' kairox.local ' } });
    expect(lastOptions(onOptionsChange).jsonData.serverName).toBe('kairox.local');

    fireEvent.change(screen.getByLabelText(/Client cert/), { target: { value: 'CERT' } });
    expect(lastOptions(onOptionsChange).secureJsonData.tlsClientCert).toBe('CERT');

    fireEvent.change(screen.getByLabelText(/Client key/), { target: { value: 'KEY' } });
    expect(lastOptions(onOptionsChange).secureJsonData.tlsClientKey).toBe('KEY');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(lastOptions(onOptionsChange).secureJsonFields.tlsClientKey).toBe(false);
  });

  it('shows the secure socks proxy toggle only when Grafana enables it', () => {
    const hidden = renderEditor();
    expect(screen.queryByLabelText(/Secure Socks Proxy/)).not.toBeInTheDocument();
    hidden.unmount();

    runtimeConfig.secureSocksDSProxyEnabled = true;
    try {
      const { onOptionsChange } = renderEditor();
      fireEvent.click(screen.getByLabelText(/Secure Socks Proxy/));
      expect(lastOptions(onOptionsChange).jsonData.enableSecureSocksProxy).toBe(true);
    } finally {
      runtimeConfig.secureSocksDSProxyEnabled = false;
    }
  });
});
