package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceBackupSchedule() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceBackupScheduleCreate,
		ReadContext:   resourceBackupScheduleRead,
		UpdateContext: resourceBackupScheduleUpdate,
		DeleteContext: resourceBackupScheduleDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"schedule": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Backup schedule. Uses Proxmox calendar event notation (e.g. 'sun 1:00', '2:00', 'mon,wed,fri 2:00').",
			},
			"storage": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Target storage for the backup.",
			},
			"mode": {
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "snapshot",
				ValidateFunc: validation.StringInSlice([]string{"stop", "suspend", "snapshot"}, false),
				Description:  "Backup mode: stop, suspend, or snapshot.",
			},
			"compress": {
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "zstd",
				ValidateFunc: validation.StringInSlice([]string{"0", "lzo", "gzip", "zstd"}, false),
				Description:  "Compression algorithm: 0 (none), lzo, gzip, or zstd.",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Enable or disable the backup job.",
			},
			"all": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Back up all known guest systems on this host.",
			},
			"vmid": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Comma-separated list of guest IDs to include in the backup (e.g. '100,101,102').",
			},
			"exclude": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Comma-separated list of guest IDs to exclude (requires 'all = true').",
			},
			"node": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only run the backup job on this node.",
			},
			"pool": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Backup all guests belonging to the specified pool.",
			},
			"notes_template": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Template string for backup notes, e.g. '{{guestname}}'.",
			},
			"mailto": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Comma-separated list of email addresses to receive notifications.",
			},
			"mailnotification": {
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "always",
				ValidateFunc: validation.StringInSlice([]string{"always", "failure"}, false),
				Description:  "When to send email notifications: always or failure.",
			},
			"prune_backups": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Prune older backups using this specification (e.g. 'keep-last=3,keep-daily=7').",
			},
			"bwlimit": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      0,
				ValidateFunc: validation.IntAtLeast(0),
				Description:  "I/O bandwidth limit in KiB/s (0 = unlimited).",
			},
			"ionice": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      7,
				ValidateFunc: validation.IntBetween(0, 8),
				Description:  "Set CFQ ionice priority (0-8). Lower values mean higher priority.",
			},
			"pigz": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      0,
				ValidateFunc: validation.IntAtLeast(0),
				Description:  "Use pigz instead of gzip when N>0. N=1 uses half of cores, N>1 uses N as thread count.",
			},
			"zstd": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      1,
				ValidateFunc: validation.IntAtLeast(0),
				Description:  "Zstd thread count. N=0 uses half of available cores, N>0 uses N as thread count.",
			},
			"protected": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "If true, mark created backups as protected.",
			},
		},
		Timeouts: resourceTimeouts(),
	}
}

func resourceBackupScheduleCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client
	lock := pmParallelBegin(pconf)
	defer lock.unlock()

	params := backupScheduleParams(d)

	exitStatus, err := client.CreateItemReturnStatus(ctx, params, "/cluster/backup")
	if err != nil {
		return diag.FromErr(fmt.Errorf("error creating backup schedule: %v, response: %s", err, exitStatus))
	}

	// Parse the JSON response to extract the backup job ID
	var response struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal([]byte(exitStatus), &response); err != nil || response.Data == "" {
		return diag.FromErr(fmt.Errorf("failed to parse backup schedule creation response %q: %v", exitStatus, err))
	}

	d.SetId(response.Data)
	return diag.FromErr(_resourceBackupScheduleRead(ctx, d, meta))
}

func resourceBackupScheduleRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	lock := pmParallelBegin(pconf)
	defer lock.unlock()
	return diag.FromErr(_resourceBackupScheduleRead(ctx, d, meta))
}

func _resourceBackupScheduleRead(ctx context.Context, d *schema.ResourceData, meta interface{}) error {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client

	jobID := d.Id()

	logger, _ := CreateSubLogger("resource_backup_schedule_read")
	logger.Info().Str("jobID", jobID).Msg("Reading backup schedule configuration")

	config, err := client.GetItemConfigMapStringInterface(ctx, "/cluster/backup/"+jobID, "backup schedule", "config")
	if err != nil {
		// Resource has been deleted outside Terraform
		d.SetId("")
		return nil
	}

	d.SetId(jobID)

	if err := backupScheduleSetState(d, config); err != nil {
		return fmt.Errorf("error reading backup schedule %s: %v", jobID, err)
	}

	logger.Debug().Str("jobID", jobID).Msgf("Finished reading backup schedule: %+v", config)
	return nil
}

func resourceBackupScheduleUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client
	lock := pmParallelBegin(pconf)
	defer lock.unlock()

	jobID := d.Id()
	params := backupScheduleParams(d)

	logger, _ := CreateSubLogger("resource_backup_schedule_update")
	logger.Info().Str("jobID", jobID).Msg("Updating backup schedule")

	if err := client.Put(ctx, params, "/cluster/backup/"+jobID); err != nil {
		return diag.FromErr(fmt.Errorf("error updating backup schedule %s: %v", jobID, err))
	}

	return diag.FromErr(_resourceBackupScheduleRead(ctx, d, meta))
}

func resourceBackupScheduleDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client
	lock := pmParallelBegin(pconf)
	defer lock.unlock()

	jobID := d.Id()

	logger, _ := CreateSubLogger("resource_backup_schedule_delete")
	logger.Info().Str("jobID", jobID).Msg("Deleting backup schedule")

	if err := client.Delete(ctx, "/cluster/backup/"+jobID); err != nil {
		return diag.FromErr(fmt.Errorf("error deleting backup schedule %s: %v", jobID, err))
	}

	return nil
}

// backupScheduleParams builds the API parameters map from Terraform resource data.
// Optional string fields are included only when non-empty, allowing the caller
// (Post/Put) to decide whether to skip or send empty values.
func backupScheduleParams(d *schema.ResourceData) map[string]interface{} {
	params := map[string]interface{}{
		"schedule":         d.Get("schedule").(string),
		"mode":             d.Get("mode").(string),
		"compress":         d.Get("compress").(string),
		"enabled":          d.Get("enabled").(bool),
		"all":              d.Get("all").(bool),
		"mailnotification": d.Get("mailnotification").(string),
		"bwlimit":          d.Get("bwlimit").(int),
		"ionice":           d.Get("ionice").(int),
		"pigz":             d.Get("pigz").(int),
		"zstd":             d.Get("zstd").(int),
		"protected":        d.Get("protected").(bool),
	}

	// Optional string fields. For unset fields the value is stored as empty
	// string "". The Create path calls client.Post (via CreateItemReturnStatus)
	// which uses paramsToBody — that helper skips empty-string values, so no
	// spurious parameters are sent on creation. The Update path calls client.Put
	// which uses paramsToBodyWithAllEmpty — that helper sends empty strings,
	// allowing unset fields to be cleared in Proxmox when the user removes them
	// from their Terraform configuration.
	optionalStrings := map[string]string{
		"storage":        "storage",
		"vmid":           "vmid",
		"exclude":        "exclude",
		"node":           "node",
		"pool":           "pool",
		"notes_template": "notes-template",
		"mailto":         "mailto",
		"prune_backups":  "prune-backups",
	}
	for tfKey, apiKey := range optionalStrings {
		if v, ok := d.GetOk(tfKey); ok {
			params[apiKey] = v.(string)
		} else {
			// Send empty string so that Put will clear the field when removed
			params[apiKey] = ""
		}
	}

	return params
}

// backupScheduleSetState maps a Proxmox API backup job config map to Terraform state.
func backupScheduleSetState(d *schema.ResourceData, config map[string]interface{}) error {
	stringFields := map[string]string{
		"schedule":         "schedule",
		"storage":          "storage",
		"mode":             "mode",
		"compress":         "compress",
		"vmid":             "vmid",
		"exclude":          "exclude",
		"node":             "node",
		"pool":             "pool",
		"mailto":           "mailto",
		"mailnotification": "mailnotification",
	}
	for apiKey, tfKey := range stringFields {
		if v, ok := config[apiKey].(string); ok {
			if err := d.Set(tfKey, v); err != nil {
				return fmt.Errorf("error setting %s: %v", tfKey, err)
			}
		}
	}

	// Fields whose API key uses hyphens map to Terraform keys with underscores
	hyphenFields := map[string]string{
		"notes-template": "notes_template",
		"prune-backups":  "prune_backups",
	}
	for apiKey, tfKey := range hyphenFields {
		if v, ok := config[apiKey].(string); ok {
			if err := d.Set(tfKey, v); err != nil {
				return fmt.Errorf("error setting %s: %v", tfKey, err)
			}
		}
	}

	// Boolean fields: Proxmox returns them as float64 (JSON numbers)
	boolFields := []string{"enabled", "all", "protected"}
	for _, key := range boolFields {
		if v, ok := config[key]; ok {
			if err := d.Set(key, backupScheduleParseBool(v)); err != nil {
				return fmt.Errorf("error setting %s: %v", key, err)
			}
		}
	}

	// Integer fields
	intFields := []string{"bwlimit", "ionice", "pigz", "zstd"}
	for _, key := range intFields {
		if v, ok := config[key]; ok {
			n, err := backupScheduleParseInt(v)
			if err != nil {
				return fmt.Errorf("error parsing %s: %v", key, err)
			}
			if err := d.Set(key, n); err != nil {
				return fmt.Errorf("error setting %s: %v", key, err)
			}
		}
	}

	return nil
}

// backupScheduleParseBool converts a Proxmox API value to a Go bool.
// The Proxmox API returns numbers (float64 in JSON) for boolean fields.
func backupScheduleParseBool(v interface{}) bool {
	switch val := v.(type) {
	case bool:
		return val
	case float64:
		return val != 0
	case int:
		return val != 0
	case string:
		return val == "1" || val == "true"
	}
	return false
}

// backupScheduleParseInt converts a Proxmox API value to a Go int.
func backupScheduleParseInt(v interface{}) (int, error) {
	switch val := v.(type) {
	case float64:
		return int(val), nil
	case int:
		return val, nil
	case string:
		return strconv.Atoi(val)
	}
	return 0, fmt.Errorf("cannot convert %T value %v to int", v, v)
}
