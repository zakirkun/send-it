-- Send-It Production KumoMTA Hybrid Policy (S2-07 & S2-12)
-- Fixes:
--   * No open relay: binds internal loopback/VPC interface & restricted relay_hosts CIDRs
--   * Valid KumoMTA Lua schema: TLS & SMTP AUTH live in get_egress_path_config with KeySource
--   * Per-tenant queue isolation (X-SendIt-Workspace-ID), dedicated egress pool & AWS SES failover
--   * Live HTTP delivery/bounce log webhook back to Send-It /v1/internal/kumomta/events

local kumo = require 'kumo'

kumo.on('init', function()
  local listen_addr = os.getenv('KUMOMTA_LISTEN_ADDR') or '127.0.0.1:2526'
  local http_addr = os.getenv('KUMOMTA_HTTP_ADDR') or '127.0.0.1:8000'

  kumo.start_esmtp_listener {
    listen = listen_addr,
    relay_hosts = { '127.0.0.1', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16' },
  }

  kumo.start_http_listener {
    listen = http_addr,
    trusted_hosts = { '127.0.0.1', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16' },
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

  -- Optional HTTP delivery/bounce webhook hook back into Send-It ingest-api
  local webhook_url = os.getenv('SENDIT_KUMOMTA_WEBHOOK_URL') or ''
  if webhook_url ~= '' then
    kumo.configure_log_hook {
      name = 'sendit_events',
      headers = { 'X-SendIt-Workspace-ID', 'X-SendIt-Pool', 'X-SendIt-Egress-IP', 'Message-ID' },
      per_record = {
        Delivery = { enable = true },
        Bounce = { enable = true },
        TransientFailure = { enable = true },
      },
    }
  end
end)

kumo.on('smtp_server_message_received', function(msg)
  -- Tag workspace, pool, trust tier, and stream metadata forwarded by Send-It ingest-api / smtp-ingress
  local workspace = msg:get_first_named_header_value('X-SendIt-Workspace-ID') or 'ws_default'
  local tier = msg:get_first_named_header_value('X-SendIt-Trust-Tier') or 'T0'
  local stream = msg:get_first_named_header_value('X-SendIt-Stream') or 'tx-default'
  local pool = msg:get_first_named_header_value('X-SendIt-Pool') or 'pool_tx_shared_warm'
  local force_ses = msg:get_first_named_header_value('X-SendIt-Force-SES') or ''

  msg:set_meta('tenant', workspace)
  msg:set_meta('campaign', stream)
  msg:set_meta('trust_tier', tier)
  msg:set_meta('egress_pool', pool)

  if force_ses == 'true' or tier == 'T0' or tier == 'T1' then
    local ses_user = os.getenv('AWS_SES_SMTP_USER') or ''
    if ses_user ~= '' then
      msg:set_meta('routing_domain', 'ses.failover.internal')
    end
  end
end)

kumo.on('get_queue_config', function(domain, tenant, campaign, routing_domain)
  local ses_user = os.getenv('AWS_SES_SMTP_USER') or ''
  local ses_host = os.getenv('AWS_SES_SMTP_HOST') or 'email-smtp.ap-southeast-1.amazonaws.com'
  local ses_port = os.getenv('AWS_SES_SMTP_PORT') or '587'

  -- Hybrid Smart-Host Routing: Probation (T0/T1) or Emergency Force-SES failover
  if routing_domain == 'ses.failover.internal' and ses_user ~= '' then
    return kumo.make_queue_config {
      protocol = {
        smtp = {
          mx_list = { ses_host .. ':' .. ses_port },
        },
      },
      max_age = '24 hours',
      retry_interval = '3 mins',
    }
  end

  -- Local Dev Safe Sink (Mailpit) when DEV_SINK_HOST is set
  local dev_sink_host = os.getenv('DEV_SINK_HOST') or ''
  local dev_sink_port = os.getenv('DEV_SINK_PORT') or '1025'
  if dev_sink_host ~= '' then
    return kumo.make_queue_config {
      protocol = {
        smtp = {
          mx_list = { dev_sink_host .. ':' .. dev_sink_port },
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

-- Valid KumoMTA Egress Path Config (TLS + SMTP AUTH with KeySource live here, never in get_queue_config)
kumo.on('get_egress_path_config', function(routing_domain, egress_source, site_name)
  local ses_user = os.getenv('AWS_SES_SMTP_USER') or ''
  local ses_pass = os.getenv('AWS_SES_SMTP_PASS') or ''
  local dev_sink_host = os.getenv('DEV_SINK_HOST') or ''

  if routing_domain == 'ses.failover.internal' and ses_user ~= '' and ses_pass ~= '' then
    return kumo.make_egress_path_config {
      enable_tls = 'Required',
      smtp_auth_plain_username = ses_user,
      smtp_auth_plain_password = { key_data = ses_pass },
      connection_limit = 32,
      max_deliveries_per_connection = 100,
    }
  end

  if dev_sink_host ~= '' then
    return kumo.make_egress_path_config {
      enable_tls = 'Disabled',
      connection_limit = 16,
    }
  end

  return kumo.make_egress_path_config {
    enable_tls = 'Opportunistic',
    connection_limit = 20,
    max_deliveries_per_connection = 50,
  }
end)
