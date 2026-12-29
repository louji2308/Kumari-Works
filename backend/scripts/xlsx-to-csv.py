"""Local convenience for trusted, small, one-sheet test workbooks. Never run as a file upload service."""
from argparse import ArgumentParser
from pathlib import Path
from zipfile import ZipFile
from decimal import Decimal
import io,csv
import openpyxl
p=ArgumentParser(description=__doc__)
p.add_argument('workbook',type=Path)
p.add_argument('out',type=Path)
a=p.parse_args()
def check(valid,msg):
    if not valid:raise SystemExit(msg)
check(a.workbook.suffix.lower()=='.xlsx' and a.workbook.stat().st_size<=8*1024**2,'Use a small .xlsx file')
with ZipFile(a.workbook) as z:
    names=z.namelist()
    check(len(names)<200 and sum(x.file_size for x in z.infolist())<24*1024**2,'Workbook too large')
    check(not any('vba' in n.lower() or 'externallinks' in n.lower() for n in names),'Remove macros and external links')
header=(Path(__file__).resolve().parents[1]/'examples/works.csv').read_text(encoding='utf8').splitlines()[0].split(',')
wb=openpyxl.load_workbook(a.workbook,read_only=True,data_only=False,keep_links=False)
check(len(wb.worksheets)==1,'Use one worksheet')
s=wb.worksheets[0]
s.reset_dimensions()
raw=io.StringIO(newline='')
w=csv.writer(raw,lineterminator='\n')
n=0
for n,row in enumerate(s.rows,1):
    check(n<=1001 and len(row)==len(header),f'Check dimensions of row {n}')
    values=[]
    for col,cell in zip(header,row):
        v=cell.value
        check(cell.data_type not in ('e','f') and type(v) in (bool,int,float,str),f'Enter a literal at {col} row {n}. Use ISO date text.')
        if isinstance(v,bool):text=str(v).lower()
        elif isinstance(v,float):text=format(Decimal(str(v)),'f')
        else:text=str(v).strip()
        check(text and text[0] not in '=+-@',f'Unsafe or blank cell at {col} row {n}')
        values.append(text)
    if n==1:check(values==header,'Match the exact headers in examples/works.csv')
    w.writerow(values)
wb.close()
check(n>1,'No data')
with a.out.open('x',encoding='utf8',newline='') as f:f.write(raw.getvalue())
print(n-1,'rows converted. Review the output and submit through the CSV validator.')
