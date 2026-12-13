package mealieimport

// The rows of a Mealie 3.33 database dump that the import reads. A field
// that is not here is not used.

type groupRow struct {
	ID        ID   `json:"id"`
	Name      Text `json:"name"`
	Slug      Text `json:"slug"`
	CreatedAt Time `json:"created_at"`
	UpdatedAt Time `json:"update_at"`
}

type householdRow struct {
	ID        ID   `json:"id"`
	GroupID   ID   `json:"group_id"`
	Name      Text `json:"name"`
	Slug      Text `json:"slug"`
	CreatedAt Time `json:"created_at"`
	UpdatedAt Time `json:"update_at"`
}

type householdPreferencesRow struct {
	HouseholdID     ID     `json:"household_id"`
	Private         Bool   `json:"private_household"`
	FirstDayOfWeek  Number `json:"first_day_of_week"`
	LockRecipeEdits Bool   `json:"lock_recipe_edits_from_other_households"`
}

type userRow struct {
	ID                 ID   `json:"id"`
	GroupID            ID   `json:"group_id"`
	HouseholdID        ID   `json:"household_id"`
	FullName           Text `json:"full_name"`
	Username           Text `json:"username"`
	Email              Text `json:"email"`
	Password           Text `json:"password"`
	AuthMethod         Text `json:"auth_method"`
	Admin              Bool `json:"admin"`
	CanManage          Bool `json:"can_manage"`
	CanManageHousehold Bool `json:"can_manage_household"`
	CanInvite          Bool `json:"can_invite"`
	CanOrganize        Bool `json:"can_organize"`
	CreatedAt          Time `json:"created_at"`
	UpdatedAt          Time `json:"update_at"`
}

type labelRow struct {
	ID        ID   `json:"id"`
	GroupID   ID   `json:"group_id"`
	Name      Text `json:"name"`
	Color     Text `json:"color"`
	CreatedAt Time `json:"created_at"`
	UpdatedAt Time `json:"update_at"`
}

// organizerRow is a tag, a category or a tool.
type organizerRow struct {
	ID        ID   `json:"id"`
	GroupID   ID   `json:"group_id"`
	Name      Text `json:"name"`
	Slug      Text `json:"slug"`
	CreatedAt Time `json:"created_at"`
	UpdatedAt Time `json:"update_at"`
}

type householdToolRow struct {
	HouseholdID ID `json:"household_id"`
	ToolID      ID `json:"tool_id"`
}

type unitRow struct {
	ID                 ID     `json:"id"`
	GroupID            ID     `json:"group_id"`
	Name               Text   `json:"name"`
	PluralName         Text   `json:"plural_name"`
	Description        Text   `json:"description"`
	Abbreviation       Text   `json:"abbreviation"`
	PluralAbbreviation Text   `json:"plural_abbreviation"`
	UseAbbreviation    Bool   `json:"use_abbreviation"`
	Fraction           Bool   `json:"fraction"`
	StandardQuantity   Number `json:"standard_quantity"`
	StandardUnit       Text   `json:"standard_unit"`
	CreatedAt          Time   `json:"created_at"`
	UpdatedAt          Time   `json:"update_at"`
}

type unitAliasRow struct {
	UnitID ID   `json:"unit_id"`
	Name   Text `json:"name"`
}

type foodRow struct {
	ID          ID   `json:"id"`
	GroupID     ID   `json:"group_id"`
	Name        Text `json:"name"`
	PluralName  Text `json:"plural_name"`
	Description Text `json:"description"`
	LabelID     ID   `json:"label_id"`
	CreatedAt   Time `json:"created_at"`
	UpdatedAt   Time `json:"update_at"`
}

type foodAliasRow struct {
	FoodID ID   `json:"food_id"`
	Name   Text `json:"name"`
}

type foodExtraRow struct {
	FoodID ID   `json:"ingredient_food_id"`
	Key    Text `json:"key_name"`
	Value  Text `json:"value"`
}

type householdFoodRow struct {
	HouseholdID ID `json:"household_id"`
	FoodID      ID `json:"food_id"`
}

type foodSubstitutionRow struct {
	ID               ID     `json:"id"`
	FoodID           ID     `json:"food_id"`
	SubstituteFoodID ID     `json:"substitute_food_id"`
	Note             Text   `json:"note"`
	Position         Number `json:"position"`
}

type recipeRow struct {
	ID             ID     `json:"id"`
	GroupID        ID     `json:"group_id"`
	UserID         ID     `json:"user_id"`
	Name           Text   `json:"name"`
	Slug           Text   `json:"slug"`
	Description    Text   `json:"description"`
	Image          Text   `json:"image"`
	PrepTime       Text   `json:"prep_time"`
	PerformTime    Text   `json:"perform_time"`
	TotalTime      Text   `json:"total_time"`
	PrepSeconds    Number `json:"prep_time_seconds"`
	PerformSeconds Number `json:"perform_time_seconds"`
	TotalSeconds   Number `json:"total_time_seconds"`
	Servings       Number `json:"recipe_servings"`
	YieldQuantity  Number `json:"recipe_yield_quantity"`
	YieldText      Text   `json:"recipe_yield"`
	SourceURL      Text   `json:"org_url"`
	DateAdded      Time   `json:"date_added"`
	DateUpdated    Time   `json:"date_updated"`
	CreatedAt      Time   `json:"created_at"`
	UpdatedAt      Time   `json:"update_at"`
}

type recipeSettingsRow struct {
	RecipeID        ID   `json:"recipe_id"`
	Public          Bool `json:"public"`
	ShowNutrition   Bool `json:"show_nutrition"`
	ShowAssets      Bool `json:"show_assets"`
	LandscapeView   Bool `json:"landscape_view"`
	DisableComments Bool `json:"disable_comments"`
	Locked          Bool `json:"locked"`
}

type recipeNutritionRow struct {
	RecipeID              ID   `json:"recipe_id"`
	Calories              Text `json:"calories"`
	CarbohydrateContent   Text `json:"carbohydrate_content"`
	CholesterolContent    Text `json:"cholesterol_content"`
	FatContent            Text `json:"fat_content"`
	FiberContent          Text `json:"fiber_content"`
	ProteinContent        Text `json:"protein_content"`
	SaturatedFatContent   Text `json:"saturated_fat_content"`
	SodiumContent         Text `json:"sodium_content"`
	SugarContent          Text `json:"sugar_content"`
	TransFatContent       Text `json:"trans_fat_content"`
	UnsaturatedFatContent Text `json:"unsaturated_fat_content"`
}

type recipeExtraRow struct {
	// Mealie spells the column with three e's.
	RecipeID ID   `json:"recipee_id"`
	Key      Text `json:"key_name"`
	Value    Text `json:"value"`
}

type ingredientRow struct {
	ID                 Number `json:"id"`
	RecipeID           ID     `json:"recipe_id"`
	Position           Number `json:"position"`
	Title              Text   `json:"title"`
	Note               Text   `json:"note"`
	Quantity           Number `json:"quantity"`
	UnitID             ID     `json:"unit_id"`
	FoodID             ID     `json:"food_id"`
	ReferenceID        ID     `json:"reference_id"`
	OriginalText       Text   `json:"original_text"`
	ReferencedRecipeID ID     `json:"referenced_recipe_id"`
}

type ingredientSubstitutionRow struct {
	ID               ID     `json:"id"`
	IngredientID     Number `json:"ingredient_id"`
	SubstituteFoodID ID     `json:"substitute_food_id"`
	Note             Text   `json:"note"`
	Position         Number `json:"position"`
}

type instructionRow struct {
	ID              ID     `json:"id"`
	RecipeID        ID     `json:"recipe_id"`
	Position        Number `json:"position"`
	Title           Text   `json:"title"`
	Summary         Text   `json:"summary"`
	Text            Text   `json:"text"`
	DurationSeconds Number `json:"duration_seconds"`
}

type instructionIngredientRow struct {
	InstructionID ID `json:"instruction_id"`
	ReferenceID   ID `json:"reference_id"`
}

type noteRow struct {
	ID       Number `json:"id"`
	RecipeID ID     `json:"recipe_id"`
	Title    Text   `json:"title"`
	Text     Text   `json:"text"`
}

type recipeAssetRow struct {
	ID       Number `json:"id"`
	RecipeID ID     `json:"recipe_id"`
	Name     Text   `json:"name"`
	FileName Text   `json:"file_name"`
}

type recipeTagRow struct {
	RecipeID ID `json:"recipe_id"`
	TagID    ID `json:"tag_id"`
}

type recipeCategoryRow struct {
	RecipeID   ID `json:"recipe_id"`
	CategoryID ID `json:"category_id"`
}

type recipeToolRow struct {
	RecipeID ID `json:"recipe_id"`
	ToolID   ID `json:"tool_id"`
}

type versionRow struct {
	Version Text `json:"version_num"`
}

// dump holds the tables that the import reads. The table tag is the name
// of the table in database.json.
type dump struct {
	Version              []versionRow                `table:"alembic_version"`
	Groups               []groupRow                  `table:"groups"`
	Households           []householdRow              `table:"households"`
	HouseholdPreferences []householdPreferencesRow   `table:"household_preferences"`
	Users                []userRow                   `table:"users"`
	Labels               []labelRow                  `table:"multi_purpose_labels"`
	Tags                 []organizerRow              `table:"tags"`
	Categories           []organizerRow              `table:"categories"`
	Tools                []organizerRow              `table:"tools"`
	HouseholdTools       []householdToolRow          `table:"households_to_tools"`
	Units                []unitRow                   `table:"ingredient_units"`
	UnitAliases          []unitAliasRow              `table:"ingredient_units_aliases"`
	Foods                []foodRow                   `table:"ingredient_foods"`
	FoodAliases          []foodAliasRow              `table:"ingredient_foods_aliases"`
	FoodExtras           []foodExtraRow              `table:"ingredient_food_extras"`
	HouseholdFoods       []householdFoodRow          `table:"households_to_ingredient_foods"`
	FoodSubstitutions    []foodSubstitutionRow       `table:"ingredient_foods_substitutions"`
	Recipes              []recipeRow                 `table:"recipes"`
	RecipeSettings       []recipeSettingsRow         `table:"recipe_settings"`
	RecipeNutrition      []recipeNutritionRow        `table:"recipe_nutrition"`
	RecipeExtras         []recipeExtraRow            `table:"api_extras"`
	Ingredients          []ingredientRow             `table:"recipes_ingredients"`
	IngredientSubs       []ingredientSubstitutionRow `table:"recipes_ingredients_substitutions"`
	Instructions         []instructionRow            `table:"recipe_instructions"`
	InstructionRefs      []instructionIngredientRow  `table:"recipe_ingredient_ref_link"`
	Notes                []noteRow                   `table:"notes"`
	Assets               []recipeAssetRow            `table:"recipe_assets"`
	RecipeTags           []recipeTagRow              `table:"recipes_to_tags"`
	RecipeCategories     []recipeCategoryRow         `table:"recipes_to_categories"`
	RecipeTools          []recipeToolRow             `table:"recipes_to_tools"`

	// Other counts the rows of each table that the import does not read.
	Other map[string]int
}
