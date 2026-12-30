'use client'
import useSWR from "swr";
import { Accordion, AccordionDetails, AccordionSummary, Alert, Chip, Divider, Grid, Link, Stack, Typography } from "@mui/material";
import ExpandMoreIcon from "@mui/icons-material/ExpandMore";
import styles from "../page.module.css";

type CveEntry = {
  id: string
  title: string
  link: string
  published: string
  vendor: string
  product: string
  text: string
}

type CveResponse = {
  shown: CveEntry[]
  unknown: CveEntry[]
  error: string
}

export default function CvePage() {
  const API_URL = "/api/public/bff/cve"
  const fetcher = async (url: string) => fetch(url).then(res => res.json())
  // Data changes at most every 4h (the reconcile cadence); refresh every 60s.
  const { data } = useSWR<CveResponse>(API_URL, fetcher, { refreshInterval: 60000, fallbackData: { shown: [], unknown: [], error: "" } })

  const shown = data?.shown ?? []
  const unknown = data?.unknown ?? []

  return (
    <Grid container spacing={2} sx={{ justifyContent: "center" }}>
      {data?.error ? (
        <Grid size={{ xs: 12 }}>
          <Alert severity="error">
            The last reconcile cycle failed — data may be stale:
            {/* A failed cycle joins one reason per entry; render every line. */}
            <Typography variant="body2" component="span" sx={{ display: "block", whiteSpace: "pre-line", mt: 0.5 }}>
              {data.error}
            </Typography>
          </Alert>
        </Grid>
      ) : null}

      <Grid size={{ xs: 12, md: 8 }}>
        <Divider style={{ marginTop: "10px", marginBottom: "10px" }}> Advisories</Divider>
        <Stack spacing={1}>
          {shown.map((entry: CveEntry) => <CveAdvisory key={entry.id} entry={entry} />)}
          {shown.length === 0 ? <Typography variant="overline">No advisories yet.</Typography> : null}
        </Stack>
      </Grid>

      <Grid size={{ xs: 12, md: 4 }}>
        <Divider style={{ marginTop: "10px", marginBottom: "10px" }}> Unknown vendors / products</Divider>
        <Typography variant="caption">
          Add these vendors or products to config/cve-sources.yaml to curate them.
        </Typography>
        <Stack spacing={1} sx={{ marginTop: "10px" }}>
          {unknown.map((entry: CveEntry) => <CveAdvisory key={entry.id} entry={entry} />)}
          {unknown.length === 0 ? <Typography variant="overline">Nothing unknown.</Typography> : null}
        </Stack>
      </Grid>
    </Grid>
  )
}

function CveAdvisory({ entry }: { entry: CveEntry }) {
  const date = entry.published ? new Date(entry.published).toLocaleString() : ""
  // product equal to vendor is the vendor-level answer for advisories with
  // no real subcategory; show the vendor alone instead of repeating it.
  const label = entry.product && entry.product !== entry.vendor ? `${entry.vendor} / ${entry.product}` : entry.vendor
  const failed = entry.product === "failed_classification"

  return (
    <Accordion>
      <AccordionSummary expandIcon={<ExpandMoreIcon />}>
        <Stack direction={"row"} spacing={1} sx={{ alignItems: "center", flexWrap: "wrap" }}>
          <Chip label={label} size="small" color={failed ? "error" : "default"} />
          <Typography variant="subtitle2">{entry.title}</Typography>
          <Typography variant="caption" color="textSecondary">{date}</Typography>
        </Stack>
      </AccordionSummary>
      <AccordionDetails>
        {/* The advisory HTML is rendered as-is: CERT.at is trusted and the
            page exists only in the internal deployment. */}
        <Link href={entry.link} target="_blank" rel="noopener" sx={{ marginBottom: "10px", display: "block" }}>{entry.link}</Link>
        <div dangerouslySetInnerHTML={{ __html: entry.text }} />
      </AccordionDetails>
    </Accordion>
  )
}
