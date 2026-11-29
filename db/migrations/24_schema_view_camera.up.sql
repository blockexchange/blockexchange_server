-- start position and look-at point of the 3d viewer (node coordinates), null: viewer default
alter table schema add column view_camera jsonb;
