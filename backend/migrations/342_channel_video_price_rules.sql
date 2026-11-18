ALTER TABLE channel_model_pricing
  ADD COLUMN IF NOT EXISTS video_price_rules JSONB NOT NULL DEFAULT '[]'::jsonb
  CHECK (jsonb_typeof(video_price_rules) = 'array');
