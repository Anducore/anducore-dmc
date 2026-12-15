export function storageMediaTypeLabelKey(mediaType?: string) {
  switch (mediaType) {
    case "hdd":
      return "Disco rígido (HDD)";
    case "ssd":
      return "SSD";
    case "nvme":
      return "SSD NVMe";
    case "emmc":
      return "eMMC";
    case "other":
      return "Outro tipo";
    default:
      return "Desconhecido";
  }
}
