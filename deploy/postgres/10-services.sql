\getenv identity_password IDENTITY_DB_PASSWORD
\getenv identity_migration_password IDENTITY_MIGRATION_PASSWORD
\getenv community_password COMMUNITY_DB_PASSWORD
\getenv community_migration_password COMMUNITY_MIGRATION_PASSWORD
\getenv timeline_password TIMELINE_DB_PASSWORD
\getenv timeline_migration_password TIMELINE_MIGRATION_PASSWORD

REVOKE CONNECT, TEMPORARY ON DATABASE postgres FROM PUBLIC;
REVOKE CONNECT, TEMPORARY ON DATABASE template1 FROM PUBLIC;

CREATE ROLE identity_app LOGIN PASSWORD :'identity_password';
CREATE ROLE identity_migrator LOGIN PASSWORD :'identity_migration_password';
CREATE DATABASE nalakarsa_identity OWNER identity_migrator;
REVOKE ALL ON DATABASE nalakarsa_identity FROM PUBLIC;
GRANT CONNECT ON DATABASE nalakarsa_identity TO identity_app;

CREATE ROLE community_app LOGIN PASSWORD :'community_password';
CREATE ROLE community_migrator LOGIN PASSWORD :'community_migration_password';
CREATE DATABASE nalakarsa_community OWNER community_migrator;
REVOKE ALL ON DATABASE nalakarsa_community FROM PUBLIC;
GRANT CONNECT ON DATABASE nalakarsa_community TO community_app;

CREATE ROLE timeline_app LOGIN PASSWORD :'timeline_password';
CREATE ROLE timeline_migrator LOGIN PASSWORD :'timeline_migration_password';
CREATE DATABASE nalakarsa_timeline OWNER timeline_migrator;
REVOKE ALL ON DATABASE nalakarsa_timeline FROM PUBLIC;
GRANT CONNECT ON DATABASE nalakarsa_timeline TO timeline_app;

\connect nalakarsa_identity
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO identity_app;
ALTER DEFAULT PRIVILEGES FOR ROLE identity_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO identity_app;
ALTER DEFAULT PRIVILEGES FOR ROLE identity_migrator IN SCHEMA public
    GRANT USAGE ON SEQUENCES TO identity_app;

\connect nalakarsa_community
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO community_app;
ALTER DEFAULT PRIVILEGES FOR ROLE community_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO community_app;
ALTER DEFAULT PRIVILEGES FOR ROLE community_migrator IN SCHEMA public
    GRANT USAGE ON SEQUENCES TO community_app;

\connect nalakarsa_timeline
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO timeline_app;
ALTER DEFAULT PRIVILEGES FOR ROLE timeline_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO timeline_app;
ALTER DEFAULT PRIVILEGES FOR ROLE timeline_migrator IN SCHEMA public
    GRANT USAGE ON SEQUENCES TO timeline_app;
