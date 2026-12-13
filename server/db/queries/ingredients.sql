-- name: ListParserUnits :many
-- Every unit of a group with all its spellings, for the ingredient parser.
SELECT id, name, plural_name, abbreviation, plural_abbreviation, use_abbreviation, fraction, aliases
FROM units
WHERE group_id = $1
ORDER BY search_norm(name), id;

-- name: ListParserFoods :many
-- Every food of a group with all its names, for the ingredient parser.
SELECT id, name, plural_name, label_id, aliases
FROM foods
WHERE group_id = $1
ORDER BY search_norm(name), id;
