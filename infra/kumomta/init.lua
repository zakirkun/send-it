-- Send-It Phase 0 KumoMTA Hybrid Policy (Local Dev + AWS SES Smart-Host Seam)
-- See docs/STACK.md & docs/FLOW.md for production TSA & IP warmup pools.

local kumo = require 'kumo'

kumo.on('init', function()
  kumo.start_esmtp_listener {
    listen = '0.0.0.0:2526',
    relay_hosts = { '0.0.0.0/0' }, -- Internal VPC/Docker network only
  }

  kumo.start_http_listener {
    listen = '0.0.0.0:8000',
    trusted_hosts = { '127.0.0.1', '::1', '172.16.0.0/12', '192.168.0.0/16' },
  }

  kumo.define_spool {
    name = 'data',
    path = '/var/spool/kumomta/data',
    kind = 'RocksDB',
  }

  kumo.define_spool {
    name = 'meta',
    path = '/var/spool/kumomta/meta',
    kind = 'RocksDB',
  }
end)

kumo.on('smtp_server_message_received', function(msg)
  -- Tag tenant & stream metadata forwarded by Send-It ingest-api / smtp-ingress
  local tier = msg:get_first_named_header_value('X-SendIt-Trust-Tier') or 'T0'
  local stream = msg:get_first_named_header_value('X-SendIt-Stream') or 'tx-default'
  msg:set_meta('tenant', tier)
  msg:set_meta('campaign', stream)
end)

kumo.on('get_queue_config', function(domain, tenant, campaign, routing_domain)
  local ses_user = os.getenv('AWS_SES_SMTP_USER') or ''
  local ses_pass = os.getenv('AWS_SES_SMTP_PASS') or ''
  local ses_host = os.getenv('AWS_SES_SMTP_HOST') or 'email-smtp.ap-southeast-1.amazonaws.com'
  local ses_port = os.getenv('AWS_SES_SMTP_PORT') or '587'

  -- Hybrid Routing: T0/T1 Probation tenants route through AWS SES when credentials are configured
  if (tenant == 'T0' or tenant == 'T1') and ses_user ~= '' and ses_pass ~= '' then
    return kumo.make_queue_config {
      protocol = {
        smtp = {
          mx_list = { ses_host .. ':' .. ses_port },
          enable_tls = 'Required',
          smtp_auth_plain_username = ses_user,
          smtp_auth_plain_password = ses_pass,
        },
      },
    }
  end

  -- Local Dev Safe Sink (Mailpit) to avoid accidental internet sends during development
  local dev_sink_host = os.getenv('DEV_SINK_HOST') or ''
  local dev_sink_port = os.getenv('DEV_SINK_PORT') or '1025'
  if dev_sink_host ~= '' then
    return kumo.make_queue_config {
      protocol = {
        smtp = {
          mx_list = { dev_sink_host .. ':' .. dev_sink_port },
          enable_tls = 'Disabled',
        },
      },
    }
  end

  -- Direct KumoMTA ISP delivery (T2-T4 production)
  return kumo.make_queue_config {
    max_age = '48 hours',
    retry_interval = '5 mins',
  }
end)
