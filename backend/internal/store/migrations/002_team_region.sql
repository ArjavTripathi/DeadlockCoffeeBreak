-- Lets the team builder show and filter by region. Teams that already exist
-- become NA, so EU ones need correcting.
ALTER TABLE teams ADD COLUMN region text NOT NULL DEFAULT 'NA' CHECK (region IN ('NA', 'EU'));
ALTER TABLE teams ALTER COLUMN region DROP DEFAULT;
