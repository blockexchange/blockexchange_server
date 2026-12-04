-- sky of the 3d viewer in the format of player:set_sky (type, base_color, textures), null: regular sky
alter table schema add column view_sky jsonb;
