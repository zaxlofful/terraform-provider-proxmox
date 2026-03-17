package proxmox

import (
	"context"
	"fmt"
	"os"
	"strings"

	pveSDK "github.com/Telmate/proxmox-api-go/proxmox"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	imageContentType = "images"
)

func resourceStorageImage() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceStorageImageCreate,
		ReadContext:   resourceStorageImageRead,
		DeleteContext: resourceStorageImageDelete,

		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"checksum_algorithm": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"checksum": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"filename": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"storage": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"pve_node": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"url": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
		},
		Timeouts: resourceTimeouts(),
	}
}

func resourceStorageImageCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)

	lock := pmParallelBegin(pconf)
	defer lock.unlock()

	url := d.Get("url").(string)
	fileName := d.Get("filename").(string)
	storage := d.Get("storage").(string)
	node := d.Get("pve_node").(string)

	client := pconf.Client
	file, err := os.CreateTemp(os.TempDir(), "*-"+fileName)
	if err != nil {
		return diag.FromErr(err)
	}
	defer os.Remove(file.Name())
	defer file.Close()
	err = _downloadFile(url, file)
	if err != nil {
		return diag.FromErr(err)
	}
	if _, err = file.Seek(0, 0); err != nil {
		return diag.FromErr(err)
	}
	err = client.Upload(ctx, node, storage, imageContentType, fileName, file)
	if err != nil {
		return diag.FromErr(err)
	}
	volId := fmt.Sprintf("%s:%s/%s", storage, imageContentType, fileName)
	d.SetId(volId)

	return resourceStorageImageRead(ctx, d, meta)
}

func resourceStorageImageRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client

	var imageFound bool
	storageContent, err := client.GetStorageContent(ctx, d.Get("storage").(string), pveSDK.NodeName(d.Get("pve_node").(string)))
	if err != nil {
		return diag.FromErr(err)
	}
	contents := storageContent["data"].([]interface{})
	for c := range contents {
		contentMap := contents[c].(map[string]interface{})
		if contentMap["volid"].(string) == d.Id() {
			imageFound = true
			break
		}
	}

	if !imageFound {
		d.SetId("")
	}

	return nil
}

func resourceStorageImageDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	pconf := meta.(*providerConfiguration)
	client := pconf.Client
	lock := pmParallelBegin(pconf)
	defer lock.unlock()

	storage := strings.SplitN(d.Id(), ":", 2)[0]
	imageURL := fmt.Sprintf("/nodes/%s/storage/%s/content/%s", d.Get("pve_node").(string), storage, d.Id())
	err := client.Delete(ctx, imageURL)
	if err != nil {
		return diag.FromErr(err)
	}
	return nil
}
