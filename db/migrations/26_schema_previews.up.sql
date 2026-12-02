-- all schemas are equal, no more schematic/map types
alter table schema drop column type;

-- one preview per schema and kind (iso_0, iso_90, iso_180, iso_270, map), no history:
-- keep only the latest screenshot of every schema as the default isometric view
alter table schema_screenshot add column kind varchar(16);
delete from schema_screenshot s using schema_screenshot n
 where n.schema_uid = s.schema_uid
 and (n.created > s.created or (n.created = s.created and n.uid > s.uid));
update schema_screenshot set kind = 'iso_0';
alter table schema_screenshot alter column kind set not null;
create unique index schema_screenshot_schema_kind on schema_screenshot(schema_uid, kind);

-- schema mtime the previews were rendered from, schemas with mtime > preview_mtime get re-rendered.
-- -1 for the existing schemas: renders the new preview kinds in the background
alter table schema add column preview_mtime bigint not null default -1;
alter table schema alter column preview_mtime set default 0;
